package indicators

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Calcolo degli indicatori. Idempotente: un valore per indicatore, periodo e valore di scomposizione
// (upsert). Un fallimento di una misura non ferma il resto: il valore diventa «nodata» con la nota «error».

// Note dei valori senza dato.
const (
	NoteMeasureMissing = "measure_missing"
	NoteIncomplete     = "incomplete"
	NoteNoDenominator  = "denominator_zero"
	NoteError          = "error"
)

type computed struct {
	num, den, value *float64
	note            string
	detail          map[string]any
	parts           map[string]float64
}

func fp(v float64) *float64 { return &v }

// runRef calcola una misura in un punto di salvataggio: se fallisce, il resto della transazione resta valido.
func (s *Service) runRef(ctx context.Context, tx pgx.Tx, env core.MeasureEnv, ref *MeasureRef) (*core.MeasureResult, string) {
	m, ok := s.MeasureByName(ref.Measure)
	if !ok {
		return nil, NoteMeasureMissing
	}
	if m.Missing != nil && len(m.Missing(ref.Params)) > 0 {
		return nil, NoteIncomplete
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, NoteError
	}
	res, err := m.Run(ctx, sp, env, ref.Params)
	if err != nil {
		_ = sp.Rollback(ctx)
		slog.Warn("misura dell'indicatore fallita", "misura", ref.Measure, "errore", err)
		return nil, NoteError
	}
	if err := sp.Commit(ctx); err != nil {
		return nil, NoteError
	}
	return &res, ""
}

// evaluate calcola il totale e le parti di un indicatore per un periodo.
func (s *Service) evaluate(ctx context.Context, tx pgx.Tx, in *IndicatorView, env core.MeasureEnv) computed {
	c := computed{detail: map[string]any{}}
	nenv := env
	if in.Breakdown != nil {
		nenv.BreakdownField = in.Breakdown.Field
		if nenv.BreakdownField == "" {
			c.note = NoteIncomplete
			return c
		}
	}
	num, note := s.runRef(ctx, tx, nenv, &in.Numerator)
	if num == nil {
		c.note = note
		return c
	}
	if num.Nothing {
		c.note = NoteNoData
		return c
	}
	c.parts = num.Parts
	switch in.Aggregate {
	case "avg":
		c.value = num.Avg
		c.num = num.Avg
	case "max":
		c.value = num.Max
		c.num = num.Max
	case "ratio":
		c.num = fp(num.Count)
		den, dnote := s.runRef(ctx, tx, env, in.Denominator)
		if den == nil {
			c.note = dnote
			return c
		}
		c.den = fp(den.Count)
		if den.Count > 0 {
			c.value = fp(num.Count / den.Count * 100)
		} else {
			c.note = NoteNoDenominator
		}
	default:
		c.num = fp(num.Count)
		c.value = fp(num.Count)
	}
	c.detail["count"] = num.Count
	if num.Avg != nil {
		c.detail["avg"] = *num.Avg
	}
	if num.Max != nil {
		c.detail["max"] = *num.Max
	}
	if (in.Aggregate == "avg" || in.Aggregate == "max") && c.value == nil {
		c.note = NoteNoData
	}
	return c
}

// NoteNoData: la misura non ha trovato nulla da misurare (per esempio l'età senza vulnerabilità aperte).
const NoteNoData = "no_data"

func (s *Service) env(ctx context.Context, tx pgx.Tx, p core.Period) (core.MeasureEnv, error) {
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return core.MeasureEnv{}, err
	}
	return core.MeasureEnv{Period: p, Loc: c.Loc, Now: s.Now()}, nil
}

// computeFor calcola e registra i valori di un indicatore per un periodo.
func (s *Service) computeFor(ctx context.Context, tx pgx.Tx, in *IndicatorView, p core.Period) error {
	env, err := s.env(ctx, tx, p)
	if err != nil {
		return err
	}
	c := s.evaluate(ctx, tx, in, env)
	status := IndicatorStatus(c.value, in.Direction, in.Target, in.Warn, in.Alert)
	if err := s.putValue(ctx, tx, in.ID, p, nil, c.num, c.den, c.value, status, c.note, c.detail); err != nil {
		return err
	}
	// Le parti si riscrivono tutte: un valore che non c'è più non resta come residuo.
	if err := reportsql.New(tx).DeleteIndicatorParts(ctx, reportsql.DeleteIndicatorPartsParams{IndicatorID: in.ID, PeriodStart: p.Start}); err != nil {
		return err
	}
	keys := make([]string, 0, len(c.parts))
	for k := range c.parts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		n := c.parts[k]
		var v *float64
		var den *float64
		if in.Aggregate == "ratio" && c.den != nil && *c.den > 0 {
			den = c.den
			v = fp(n / *c.den * 100)
		} else if in.Aggregate == "count" {
			v = fp(n)
		}
		key := k
		if err := s.putValue(ctx, tx, in.ID, p, &key, fp(n), den, v, IndicatorStatus(v, in.Direction, in.Target, in.Warn, in.Alert), "", map[string]any{}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) putValue(ctx context.Context, tx pgx.Tx, id string, p core.Period, part *string, num, den, val *float64, status, note string, detail map[string]any) error {
	d, _ := json.Marshal(detail)
	return reportsql.New(tx).PutIndicatorValue(ctx, reportsql.PutIndicatorValueParams{ID: db.NewID(), IndicatorID: id, PeriodStart: p.Start,
		PeriodEnd: p.StoredEnd(), BreakdownValue: part, Numerator: num, Denominator: den, Value: val, Status: status, Note: note, Detail: d})
}

// ComputeByID ricalcola il periodo corrente di un indicatore (anche se non è attivo, per la modifica).
func (s *Service) ComputeByID(ctx context.Context, tx pgx.Tx, id string) error {
	in, err := s.loadIndicator(ctx, tx, id)
	if err != nil {
		return err
	}
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return err
	}
	return s.computeFor(ctx, tx, in, periodOf(in.Period, c.Today))
}

// ComputeByKey: come ComputeByID, per chiave.
func (s *Service) ComputeByKey(ctx context.Context, tx pgx.Tx, key string) error {
	return s.ComputeByID(ctx, tx, key)
}

// Compute è «Ricalcola» a mano: il periodo corrente e, per i periodi di calendario, quello appena chiuso.
func (s *Service) Compute(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*IndicatorView, error) {
	if !CanConfigureIndicators(actor) {
		return nil, engine.ErrForbidden
	}
	in, err := s.loadIndicator(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	if prev, ok := previousPeriod(in.Period, c.Today); ok {
		if err := s.computeFor(ctx, tx, in, prev); err != nil {
			return nil, err
		}
	}
	if err := s.computeFor(ctx, tx, in, periodOf(in.Period, c.Today)); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "report.indicator.compute", EntityType: "indicator", EntityID: in.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.IndicatorAudit{Key: in.Key}); err != nil {
		return nil, err
	}
	return s.GetIndicator(ctx, tx, actor, in.ID)
}

// ---------------------------------------------------------------------------
// Job

// RunIndicators calcola gli indicatori a intervalli (ogni ora il periodo corrente; il periodo appena chiuso una
// volta, dopo la sua fine) finché ctx non è chiuso. Sul modello di RunReminders.
func (s *Service) RunIndicators(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Hour
	}
	run := func() {
		finish := telemetry.Job(ctx, "indicators")
		n, err := s.CheckIndicators(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("calcolo degli indicatori", "errore", err)
		} else if n > 0 {
			log.Info("indicatori calcolati", "numero", n)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// CheckIndicators calcola gli indicatori di tutti i tenant, uno per transazione.
func (s *Service) CheckIndicators(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := reportsql.New(d.Owner).ActiveTenantIDs(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.CheckIndicatorsTenant(ctx, tx)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckIndicatorsTenant calcola nel tenant della transazione gli indicatori attivi che oggi non sono ancora stati
// calcolati, e chiude il periodo precedente se non è stato calcolato dopo la sua fine. Restituisce quanti.
func (s *Service) CheckIndicatorsTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return 0, err
	}
	q := reportsql.New(tx)
	rows, err := q.ListEnabledIndicators(ctx)
	if err != nil {
		return 0, err
	}
	var list []*IndicatorView
	for _, r := range rows {
		in, err := indicatorFromRow(indicatorRow(r))
		if err != nil {
			return 0, err
		}
		list = append(list, in)
	}
	n := 0
	for _, in := range list {
		cur := periodOf(in.Period, c.Today)
		last, err := q.LastIndicatorComputation(ctx, reportsql.LastIndicatorComputationParams{IndicatorID: in.ID, PeriodStart: cur.Start})
		if err != nil {
			return n, err
		}
		if prev, ok := previousPeriod(in.Period, c.Today); ok {
			pl, err := q.LastIndicatorComputation(ctx, reportsql.LastIndicatorComputationParams{IndicatorID: in.ID, PeriodStart: prev.Start})
			if err != nil {
				return n, err
			}
			if pl == nil || pl.Before(time.Date(prev.End.Year(), prev.End.Month(), prev.End.Day(), 0, 0, 0, 0, c.Loc)) {
				if err := s.computeFor(ctx, tx, in, prev); err != nil {
					return n, err
				}
				n++
			}
		}
		// Il periodo corrente si ricalcola a ogni giro (un'ora): i dati arrivati dopo, per esempio un import o i
		// dati di una organizzazione appena creata, si vedono senza aspettare il giorno dopo.
		if last != nil && time.Since(*last) < 50*time.Minute {
			continue // calcolato da poco
		}
		if err := s.computeFor(ctx, tx, in, cur); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
