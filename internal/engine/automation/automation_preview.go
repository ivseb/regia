package automation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/facts"
	"regia/internal/engine/internal/controlsql"
)

// RuleRunItem è un'esecuzione di una regola a tempo o periodica.
type RuleRunItem struct {
	ElementKey   string    `json:"element_key"`
	ElementTitle string    `json:"element_title"`
	Occurrence   string    `json:"occurrence"`
	Version      int       `json:"version"`
	Status       string    `json:"status"`
	Note         string    `json:"note,omitempty"`
	FiredAt      time.Time `json:"fired_at"`
}

// RuleRuns elenca le ultime esecuzioni di una regola di un processo (process.admin).
func (s *Service) RuleRuns(ctx context.Context, tx pgx.Tx, actor core.Actor, processKey, ruleKey string, limit int) ([]RuleRunItem, error) {
	if err := RequireProcess(ctx, tx, actor, processKey); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := controlsql.New(tx).RuleRunsOfRule(ctx, controlsql.RuleRunsOfRuleParams{Process: processKey, RuleKey: ruleKey, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]RuleRunItem, len(rows))
	for i, r := range rows {
		out[i] = RuleRunItem{ElementKey: r.ElementKey, ElementTitle: r.ElementTitle, Occurrence: r.Occurrence,
			Version: int(r.Version), Status: r.Status, Note: r.Note, FiredAt: r.FiredAt}
	}
	return out, nil
}

// RulePreview è l'anteprima di una regola: quanti elementi del tipo la farebbero scattare.
type RulePreview struct {
	facts.ConditionCount
	Event RuleEvent `json:"event"`
	// From e To: la finestra dell'anteprima (giorni nel fuso del tenant).
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// PreviewRule conta gli elementi del tipo (leggibili dalla persona) su cui la regola
// scatterebbe: per «at:» nei prossimi days giorni (occorrenze da oggi a oggi+days, con la
// condizione valutata sui dati di oggi), per «every:» al prossimo giro, per gli altri eventi
// oggi (come /conditions/count).
func (s *Service) PreviewRule(ctx context.Context, tx pgx.Tx, actor core.Actor, typeKey, on, when string, days int) (*RulePreview, error) {
	if err := RequireProcessAny(ctx, tx, actor); err != nil {
		return nil, err
	}
	ev, err := ParseRuleEvent(on)
	if err != nil {
		return &RulePreview{ConditionCount: facts.ConditionCount{Error: err.Error(), Items: []facts.ConditionItem{}}}, nil
	}
	if days <= 0 || days > 366 {
		days = 30
	}
	if !ev.Timed() {
		cc, err := s.CountCondition(ctx, tx, actor, when, typeKey)
		if err != nil {
			return nil, err
		}
		return &RulePreview{ConditionCount: *cc, Event: ev}, nil
	}
	out := &RulePreview{ConditionCount: facts.ConditionCount{Items: []facts.ConditionItem{}}, Event: ev}
	c, err := core.ParseCondition(when)
	if err != nil {
		out.Error = err.Error()
		return out, nil
	}
	out.OK = true
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	loc := TenantLocation(ctx, tx)
	today := dateOnly(time.Now().In(loc))
	last := today.AddDate(0, 0, days)
	out.From, out.To = previewWindow(ev, today, last)
	dates, ok, err := s.previewDates(ctx, tx, t.ID, ev)
	if err != nil {
		return nil, err
	}
	if !ok {
		out.OK, out.Error = false, fmt.Sprintf("data %q non disponibile per il tipo", ev.Date)
		return out, nil
	}
	ids, err := controlsql.New(tx).OpenElementIDsOfType(ctx, controlsql.OpenElementIDsOfTypeParams{TypeID: t.ID, MaxRows: facts.MaxCountElements + 1})
	if err != nil {
		return nil, err
	}
	if len(ids) > facts.MaxCountElements {
		ids, out.Truncated = ids[:facts.MaxCountElements], true
	}
	for _, id := range ids {
		if ev.Kind == "at" && !previewInWindow(dates, id, ev, loc, today, last) {
			continue
		}
		el, err := s.Get(ctx, tx, actor, id)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out.Total++
		if err := s.previewMatch(ctx, tx, c, el, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// previewMatch valuta la condizione sui dati dell'elemento e, se è vera, lo conta tra i corrispondenti (e tra i primi cinque esempi).
func (s *Service) previewMatch(ctx context.Context, tx pgx.Tx, c core.Condition, el *core.Element, out *RulePreview) error {
	f, err := s.ElementFacts(ctx, tx, el)
	if err != nil {
		return err
	}
	if c.Eval(f) {
		out.Matched++
		if len(out.Items) < 5 {
			out.Items = append(out.Items, facts.ConditionItem{Key: el.Key, Title: el.Title})
		}
	}
	return nil
}

// previewWindow dà la finestra dell'anteprima: per le regole periodiche il prossimo giro, per le altre da oggi a last.
func previewWindow(ev RuleEvent, today, last time.Time) (from, to string) {
	if ev.Kind == "every" {
		next := today
		for ev.Weekday != 0 && isoWeekday(next) != ev.Weekday {
			next = next.AddDate(0, 0, 1)
		}
		return next.Format(time.DateOnly), next.Format(time.DateOnly)
	}
	return today.Format(time.DateOnly), last.Format(time.DateOnly)
}

// previewDates legge la data di ogni elemento del tipo per le regole «at:»; ok = false se la data non è
// più disponibile per il tipo. Per gli altri eventi non legge niente.
func (s *Service) previewDates(ctx context.Context, tx pgx.Tx, typeID string, ev RuleEvent) (dates map[string]time.Time, ok bool, err error) {
	dates = map[string]time.Time{}
	if ev.Kind != "at" {
		return dates, true, nil
	}
	ds, err := s.DateSources(ctx, tx, typeID)
	if err != nil {
		return nil, false, err
	}
	src, found := FindDate(ds, ev.Date)
	if !found {
		return nil, false, nil
	}
	// SQL testuale: come in occurrences, la sorgente della data arriva dai moduli.
	rows, err := tx.Query(ctx, `with d as (`+src.Sql+`) select d.element_id::text, d.at from d
		join elements e on e.id = d.element_id where e.type_id = $1`, typeID)
	if err != nil {
		return nil, false, err
	}
	var id string
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&id, &at}, func() error { dates[id] = at; return nil }); err != nil {
		return nil, false, err
	}
	return dates, true, nil
}

// previewInWindow dice se l'occorrenza dell'elemento (la sua data spostata dello scarto) cade tra oggi e last.
func previewInWindow(dates map[string]time.Time, id string, ev RuleEvent, loc *time.Location, today, last time.Time) bool {
	at, ok := dates[id]
	if !ok {
		return false
	}
	occ := tenantDay(at, loc).AddDate(0, 0, ev.Offset)
	return !occ.Before(today) && !occ.After(last)
}
