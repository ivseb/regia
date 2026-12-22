package timesheet

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/modules/work/items"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Ore lavorate (time tracking): inserimento rapido dalle card e dal dettaglio. Le ore vanno in
// work_logs, la stessa tabella delle ore inserite dalla Finanza; il costo lo calcola il
// modulo finance (finance.CostWorkLogs) in una transazione di sistema separata, così chi
// registra le ore non vede tariffe né importi.

// TimeInput registra ore su un elemento, per chi le inserisce.
type TimeInput struct {
	Hours    float64 `json:"hours"`
	Duration string  `json:"duration"` // in alternativa: "1h 30m", "2h", "1g"
	Date     string  `json:"date"`     // AAAA-MM-GG; vuota = oggi
	Text     string  `json:"text"`
}

// TimeEntry è una registrazione di ore, senza costi.
type TimeEntry struct {
	ID         string  `json:"id"`
	ElementKey string  `json:"element_key"`
	MemberID   string  `json:"member_id"`
	Member     string  `json:"member"`
	Date       string  `json:"date"`
	Minutes    int     `json:"minutes"`
	Text       *string `json:"text"`
	Mine       bool    `json:"mine"`
}

// TimeSummary sono le ore di un elemento: le sue registrazioni e il totale con i figli.
type TimeSummary struct {
	Entries      []TimeEntry `json:"entries"`
	Minutes      int64       `json:"minutes"`       // sull'elemento
	TotalMinutes int64       `json:"total_minutes"` // con tutta la discendenza (story → task)
	Estimate     *float64    `json:"estimate"`      // minuti stimati (campo "stima")
	CanLog       bool        `json:"can_log"`
	// Partial: sull'elemento ci sono ore di altri che chi guarda non può leggere (memberScope); contano nei totali.
	Partial bool `json:"partial"`
}

// LogTime registra le ore dell'attore sull'elemento e restituisce l'id della registrazione
// (da passare a finance.CostWorkLogs).
func (s *Service) LogTime(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in TimeInput) (string, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return "", err
	}
	if ok, err := canLog(ctx, tx, actor, el); err != nil || !ok {
		return "", core.FirstErr(err, engine.ErrForbidden)
	}
	minutes := int(math.Round(in.Hours * 60))
	if d := strings.TrimSpace(in.Duration); d != "" {
		// Un numero da solo è in ore ("2", "1,5"); altrimenti una durata ("1h30", "1h 30m", "1g").
		m, err := ParseMinutes(d)
		if err != nil {
			return "", engine.InvalidParams("validation.work.duration_invalid", "duration", map[string]any{"detail": err.Error()}, "%s", err.Error())
		}
		minutes = m
	}
	if minutes <= 0 || minutes > 24*60 {
		return "", engine.InvalidCode("validation.work.time_entry_range", "hours", "le ore di una registrazione sono tra 1 minuto e 24 ore")
	}
	day := time.Now()
	if strings.TrimSpace(in.Date) != "" {
		if day, err = time.Parse(time.DateOnly, strings.TrimSpace(in.Date)); err != nil {
			return "", engine.InvalidCode("validation.date_invalid", "date", "data non valida (AAAA-MM-GG)")
		}
	}
	if day.After(time.Now().AddDate(0, 0, 1)) {
		return "", engine.InvalidCode("validation.work.hours_in_future", "date", "non si registrano ore nel futuro")
	}
	if st, err := loadTimeSettings(ctx, tx); err != nil {
		return "", err
	} else if err := checkOpen(ctx, tx, st, actor.MemberID, day); err != nil {
		return "", err
	}
	text := strings.TrimSpace(in.Text)
	if len(text) > 1000 {
		return "", engine.TooLong("text", 1000, "nota troppo lunga (massimo 1000 caratteri)")
	}
	// Ruolo con cui si lavora (per la tariffa di ruolo): la funzione (job_profile) della persona.
	q := timesql.New(tx)
	role, err := q.MemberJobProfile(ctx, actor.MemberID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	id := db.NewID()
	if err := q.InsertWorkLog(ctx, timesql.InsertWorkLogParams{ID: id, ElementID: el.ID, MemberID: actor.MemberID, WorkDate: day,
		Minutes: int32(minutes), RoleKey: role, Text: sqlval.OptionalString(text)}); err != nil {
		return "", err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "time",
		timeActivity{Minutes: minutes, Date: day.Format(time.DateOnly)}, nil); err != nil {
		return "", err
	}
	return id, audit.AppendPayload(ctx, tx, audit.Event{Action: "work_log.create", EntityType: "work_log", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		logAudit{ElementID: el.ID, MemberID: actor.MemberID, Minutes: minutes, Source: "work"})
}

// canLog: chi può scrivere gli elementi, l'assegnatario, i membri del team dello spazio e, sulle
// voci di piano dei progetti, i membri del team su cui sono pianificate.
func canLog(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	if (el.AssigneeID != nil && *el.AssigneeID == actor.MemberID) || engine.WritesOn(actor, el.UnitID, el.SharedWrite) {
		return true, nil
	}
	if ok, err := core.InTeam(ctx, tx, actor, el.SpaceID); err != nil || ok {
		return ok, err
	}
	return items.OnPlanTeam(ctx, tx, actor, el.ID)
}

// TimeOf restituisce le ore registrate sull'elemento (ultime 200) e i totali. Chi ha lavorato quanto si vede come nel
// report delle ore: le proprie, quelle dei team che si guidano, o tutte; i totali dell'elemento invece li vedono tutti.
func (s *Service) TimeOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*TimeSummary, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out := &TimeSummary{Entries: []TimeEntry{}}
	if out.CanLog, err = canLog(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	hours, err := HoursOf(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	q := timesql.New(tx)
	rows, err := q.ElementTimeEntries(ctx, timesql.ElementTimeEntriesParams{ElementID: el.ID, Members: hours})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Entries = append(out.Entries, TimeEntry{ID: r.ID, ElementKey: r.ElementKey, MemberID: r.MemberID, Member: r.Member, Date: r.Date,
			Minutes: int(r.Minutes), Text: r.Text, Mine: r.MemberID == actor.MemberID})
	}
	totals, err := q.ElementTimeTotals(ctx, timesql.ElementTimeTotalsParams{ElementID: el.ID, Members: hours})
	if err != nil {
		return nil, err
	}
	out.Minutes, out.TotalMinutes, out.Partial = totals.Minutes, totals.TotalMinutes, totals.Partial
	if v, ok := el.Fields[core.FieldEstimate].(float64); ok {
		out.Estimate = &v
	}
	return out, nil
}

// DeleteTime cancella una propria registrazione (con le eventuali voci di costo, in cascata).
func (s *Service) DeleteTime(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	q := timesql.New(tx)
	log, err := q.WorkLogOf(ctx, id)
	elementID, memberID, day := log.ElementID, log.MemberID, log.WorkDate
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if memberID != actor.MemberID && !actor.Has("finance.write") {
		return engine.ErrForbidden
	}
	if _, err := s.Eng.Get(ctx, tx, actor, elementID); err != nil {
		return err
	}
	if st, err := loadTimeSettings(ctx, tx); err != nil {
		return err
	} else if err := checkOpen(ctx, tx, st, memberID, day); err != nil {
		return err
	}
	if err := q.DeleteWorkLog(ctx, id); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "work", "time.removed", nil, removedLogActivity{ID: id}); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "work_log.delete", EntityType: "work_log", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, elementAudit{ElementID: elementID})
}
