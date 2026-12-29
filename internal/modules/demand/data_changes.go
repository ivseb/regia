package demand

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/sqlval"
)

// Che cosa cambia davvero nei dati della domanda, dato per dato, con il valore di prima.
//
// Serve a tre cose: rifiutare o far correggere i dati bloccati dalla fase, scrivere nella storia da che
// valore a che valore si è passati, e dire prima di confermare che cosa si muove con l'unità richiedente.

// dataChange è un dato della domanda che cambia. Key è quella del fatto del processo (estimate_max, driver, unit…).
type dataChange struct {
	Key  string             `json:"key"`
	Kind string             `json:"kind"`
	From engine.LockedValue `json:"from"`
	To   engine.LockedValue `json:"to"`
}

// dataHistory è la modifica nella storia: ciò che è arrivato, e i valori di prima e di dopo.
type dataHistory struct {
	Data
	Changes []dataChange `json:"changes,omitempty"`
}

// changesOf elenca i dati che la modifica cambia davvero; quelli mandati uguali a ora non contano.
func changesOf(ctx context.Context, tx pgx.Tx, el *engine.Element, d Data) ([]dataChange, error) {
	cur, err := requestsql.New(tx).DataForLocks(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []dataChange
	add := func(changed bool, key, kind string, from, to any) {
		if changed {
			out = append(out, dataChange{Key: key, Kind: kind, From: engine.LockedValue{Value: from}, To: engine.LockedValue{Value: to}})
		}
	}
	text := func(key, kind string, next, now *string) { // "" svuota
		add(next != nil && *next != sqlval.Deref(now), key, kind, now, sqlval.OptionalString(sqlval.Deref(next)))
	}
	amount := func(key, column string, next, now *int64) {
		// Svuotare una stima è cambiarla: vale lo stesso blocco.
		add(next != nil && (now == nil || *next != *now) || d.clears(column) && now != nil, key, "money", now, next)
	}
	amount("estimate_min", "estimate_low_cents", d.EstimateLowCents, cur.EstimateLowCents)
	amount("estimate_max", "estimate_high_cents", d.EstimateHighCents, cur.EstimateHighCents)
	add(d.IsMandatory != nil && *d.IsMandatory != cur.IsMandatory, "mandatory", "bool", cur.IsMandatory, d.IsMandatory)
	text("regulatory_deadline", "date", d.RegulatoryDeadline, optionalDay(cur.RegulatoryDeadline))
	text("driver", "driver", d.Driver, cur.Driver)
	text("unit", "unit", d.RequestingUnitID, cur.RequestingUnitID)
	days, had := d.EstimateEffortDays, cur.EstimateEffortDays
	add(days != nil && (had == nil || *days != *had) || d.clears("estimate_effort_days") && had != nil, "person_days", "days", had, days)
	text("desired_date", "date", d.DesiredDate, optionalDay(cur.DesiredDate))
	add(d.Currency != nil && *d.Currency != cur.Currency, "currency", "text", cur.Currency, d.Currency)
	if d.periodChanges(el) {
		from, to := periodOf(el)
		add(true, lockPeriod, "period", quarterRange(from, to), quarterRange(d.PeriodFrom, d.PeriodTo))
	}
	return out, changeNames(ctx, tx, out)
}

// quarterRange scrive il periodo come «2027-Q1/2027-Q3»; vuoto se manca.
func quarterRange(from, to *string) any {
	if sqlval.Deref(from) == "" || sqlval.Deref(to) == "" {
		return nil
	}
	return *from + "/" + *to
}

// changeNames dà il nome alle unità e alle motivazioni dell'organizzazione: nella storia un identificatore non dice nulla.
func changeNames(ctx context.Context, tx pgx.Tx, changes []dataChange) error {
	for i, c := range changes {
		if c.Kind == "driver" {
			drivers, err := ListDrivers(ctx, tx)
			if err != nil {
				return err
			}
			for _, v := range []*engine.LockedValue{&changes[i].From, &changes[i].To} {
				if key, _ := v.Value.(*string); key != nil {
					v.Label = drivers.custom(*key)
				}
			}
		}
		if c.Kind != "unit" {
			continue
		}
		for _, v := range []*engine.LockedValue{&changes[i].From, &changes[i].To} {
			id, _ := v.Value.(*string)
			if id == nil {
				continue
			}
			name, err := requestsql.New(tx).UnitName(ctx, *id)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			v.Label = name
		}
	}
	return nil
}

// lockedOf sono i dati che cambiano e che la fase della richiesta blocca.
func (s *Service) lockedOf(ctx context.Context, tx pgx.Tx, el *engine.Element, changes []dataChange) ([]engine.FieldLock, error) {
	keys := make([]string, len(changes))
	for i, c := range changes {
		keys[i] = c.Key
	}
	return s.eng.LockedData(ctx, tx, el, keys...)
}

// passLocks fa correggere i dati bloccati a chi può, con il motivo, e restituisce le chiavi corrette.
func (s *Service) passLocks(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, changes []dataChange) (map[string]bool, error) {
	locks, err := s.lockedOf(ctx, tx, el, changes)
	if err != nil || len(locks) == 0 {
		return nil, err
	}
	done := map[string]bool{}
	corrections := make([]engine.Correction, 0, len(locks))
	for _, l := range locks {
		for _, c := range changes {
			if c.Key != l.Key {
				continue
			}
			x := engine.Correction{FieldLock: l, Kind: c.Kind, Before: c.From.Value, After: c.To.Value, BeforeLabel: c.From.Label, AfterLabel: c.To.Label}
			if c.Key == "unit" {
				if x.Effect, err = unitEffect(ctx, tx, el.ID); err != nil {
					return nil, err
				}
			}
			corrections, done[l.Key] = append(corrections, x), true
		}
	}
	return done, s.eng.PassLocks(ctx, tx, actor, el, corrections, false)
}

// unitEffect: i budget nuovi seguono l'unità richiedente, quelli già collegati a uno stanziamento restano
// dove sono finché la Finanza non li sposta.
func unitEffect(ctx context.Context, tx pgx.Tx, elementID string) (*engine.CorrectionEffect, error) {
	linked, err := requestsql.New(tx).LinkedBudgetUnits(ctx, elementID)
	if err != nil {
		return nil, err
	}
	if len(linked) > 0 {
		names := slices.DeleteFunc(linked, func(n string) bool { return n == "" })
		return &engine.CorrectionEffect{Key: "unit_linked", Names: names}, nil
	}
	return &engine.CorrectionEffect{Key: "unit"}, nil
}

// OnlyCorrections dice se la modifica è solo la correzione di dati bloccati, per chi può farla: passa anche
// quando la richiesta in portafoglio è ferma (frozen.go).
func (s *Service) OnlyCorrections(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, d Data) (bool, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil || el.TypeKey != TypeKey {
		return false, err
	}
	if err := d.validateAll(ctx, tx); err != nil {
		return false, err
	}
	changes, err := changesOf(ctx, tx, el, d)
	if err != nil {
		return false, err
	}
	locks, err := s.lockedOf(ctx, tx, el, changes)
	if err != nil {
		return false, err
	}
	return s.eng.OnlyCorrections(ctx, tx, actor, el, len(changes), locks)
}
