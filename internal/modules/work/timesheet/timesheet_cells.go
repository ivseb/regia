package timesheet

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
)

// CellInput è una cella da impostare: durata scritta a mano ("1h30", "1,5", "0" per svuotare).
type CellInput struct {
	Element  string `json:"element"`
	Date     string `json:"date"`
	Duration string `json:"duration"`
}

// CellsResult: le registrazioni toccate (per il calcolo dei costi) e i totali dei giorni.
type CellsResult struct {
	Logs    []string       `json:"-"`
	Changed int            `json:"changed"`
	Days    map[string]int `json:"days"`
}

// SetCells imposta il totale di una o più celle del timesheet dell'attore, in una transazione.
// Una cella con più registrazioni (ore rapide con note) si aggiusta dalla più recente.
func (s *Service) SetCells(ctx context.Context, tx pgx.Tx, actor engine.Actor, cells []CellInput) (*CellsResult, error) {
	if len(cells) == 0 || len(cells) > 400 {
		return nil, engine.InvalidCode("validation.work.cells_range", "cells", "da 1 a 400 celle per volta")
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	res := &CellsResult{Days: map[string]int{}}
	elCache := map[string]*engine.Element{}
	limit := calendar.Day(time.Now()).AddDate(0, 0, 1)
	dates := map[string]time.Time{}
	for _, c := range cells {
		day, err := s.setOneCell(ctx, tx, actor, st, c, limit, elCache, res)
		if err != nil {
			return nil, err
		}
		dates[day.Format(time.DateOnly)] = day
	}
	// Tetto giornaliero: la somma di tutti gli elementi del giorno.
	for ds := range dates {
		sum, err := timesql.New(tx).DayMinutes(ctx, timesql.DayMinutesParams{MemberID: actor.MemberID, WorkDate: dates[ds]})
		if err != nil {
			return nil, err
		}
		total := int(sum)
		if total > st.MaxDayMinutes {
			return nil, engine.InvalidParams("validation.work.day_over_max", "duration", map[string]any{"date": dates[ds].Format("02/01"), "max": hoursText(st.MaxDayMinutes), "total": hoursText(total)}, "il %s supera il massimo di %s ore al giorno (sono %s)", dates[ds].Format("02/01"), hoursText(st.MaxDayMinutes), hoursText(total))
		}
		res.Days[ds] = total
	}
	if res.Changed > 0 {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.update", EntityType: "member", EntityID: actor.MemberID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, cellsAudit{Cells: res.Changed}); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// setOneCell controlla e applica una cella (data, durata, permesso sull'elemento) e restituisce il giorno toccato.
func (s *Service) setOneCell(ctx context.Context, tx pgx.Tx, actor engine.Actor, st TimeSettings, c CellInput, limit time.Time, elCache map[string]*engine.Element, res *CellsResult) (time.Time, error) {
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(c.Date))
	if err != nil {
		return time.Time{}, engine.InvalidCode("validation.date_invalid", "date", "data non valida (AAAA-MM-GG)")
	}
	if day.After(limit) {
		return time.Time{}, engine.InvalidCode("validation.work.hours_in_future", "date", "non si registrano ore nel futuro")
	}
	if err := checkOpen(ctx, tx, st, actor.MemberID, day); err != nil {
		return time.Time{}, err
	}
	minutes, err := ParseMinutes(c.Duration)
	if err != nil {
		return time.Time{}, engine.InvalidParams("validation.work.duration_invalid", "duration", map[string]any{"detail": err.Error()}, "%s", err.Error())
	}
	if minutes > 24*60 {
		return time.Time{}, engine.InvalidCode("validation.work.day_24h", "duration", "al massimo 24 ore in un giorno")
	}
	el := elCache[c.Element]
	if el == nil {
		if el, err = s.Eng.Get(ctx, tx, actor, c.Element); err != nil {
			return time.Time{}, err
		}
		if ok, err := canLog(ctx, tx, actor, el); err != nil || !ok {
			return time.Time{}, core.FirstErr(err, engine.ErrForbidden)
		}
		elCache[c.Element] = el
	}
	ids, changed, err := s.setCell(ctx, tx, actor, el, day, minutes)
	if err != nil {
		return time.Time{}, err
	}
	res.Logs = append(res.Logs, ids...)
	if changed {
		res.Changed++
	}
	return day, nil
}

func hoursText(m int) string {
	if m%60 == 0 {
		return fmt.Sprintf("%d", m/60)
	}
	return strings.Replace(fmt.Sprintf("%.1f", float64(m)/60), ".", ",", 1)
}

// setCell porta la cella (persona, elemento, giorno) a minutes. Restituisce le registrazioni
// scritte o aggiornate (da ricalcolare nei costi).
func (s *Service) setCell(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, day time.Time, minutes int) ([]string, bool, error) {
	ds := day.Format(time.DateOnly)
	q := timesql.New(tx)
	logs, err := q.CellLogs(ctx, timesql.CellLogsParams{MemberID: actor.MemberID, ElementID: el.ID, WorkDate: day})
	if err != nil {
		return nil, false, err
	}
	old := 0
	for _, l := range logs {
		old += int(l.Minutes)
	}
	if old == minutes {
		return nil, false, nil
	}
	touched, err := s.rewriteCell(ctx, q, actor, el, day, logs, old, minutes)
	if err != nil {
		return nil, false, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "time",
		cellActivity{Minutes: minutes, Date: ds, Timesheet: true}, cellPrevious{Minutes: old}); err != nil {
		return nil, false, err
	}
	return touched, true, nil
}

// rewriteCell scrive le registrazioni della cella: le toglie, ne aggiunge una o accorcia quelle
// più recenti, secondo la differenza fra il valore di prima e il nuovo.
func (s *Service) rewriteCell(ctx context.Context, q *timesql.Queries, actor engine.Actor, el *engine.Element, day time.Time,
	logs []timesql.CellLogsRow, old, minutes int) ([]string, error) {
	var touched []string
	switch {
	case minutes == 0:
		for _, l := range logs {
			if err := q.DeleteWorkLog(ctx, l.ID); err != nil {
				return nil, err
			}
		}
	case minutes > old && len(logs) > 0:
		if err := q.AddLogMinutes(ctx, timesql.AddLogMinutesParams{Delta: int32(minutes - old), ID: logs[0].ID}); err != nil {
			return nil, err
		}
		touched = append(touched, logs[0].ID)
	case minutes > old:
		role, err := q.MemberJobProfile(ctx, actor.MemberID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		id := db.NewID()
		if err := q.InsertCellLog(ctx, timesql.InsertCellLogParams{ID: id, ElementID: el.ID, MemberID: actor.MemberID, WorkDate: day,
			Minutes: int32(minutes), RoleKey: role}); err != nil {
			return nil, err
		}
		touched = append(touched, id)
	default: // meno di prima: si toglie dalle registrazioni più recenti
		left := old - minutes
		for _, l := range logs {
			if left <= 0 {
				break
			}
			if int(l.Minutes) <= left {
				if err := q.DeleteWorkLog(ctx, l.ID); err != nil {
					return nil, err
				}
				left -= int(l.Minutes)
				continue
			}
			if err := q.SubLogMinutes(ctx, timesql.SubLogMinutesParams{Delta: int32(left), ID: l.ID}); err != nil {
				return nil, err
			}
			touched = append(touched, l.ID)
			left = 0
		}
	}
	return touched, nil
}
