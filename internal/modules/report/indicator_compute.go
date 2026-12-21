package report

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
func (s *Service) runRef(ctx context.Context, tx pgx.Tx, env MeasureEnv, ref *MeasureRef) (*MeasureResult, string) {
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
func (s *Service) evaluate(ctx context.Context, tx pgx.Tx, in *IndicatorView, env MeasureEnv) computed {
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

func (s *Service) env(ctx context.Context, tx pgx.Tx, p Period) (MeasureEnv, error) {
	c, err := s.clock(ctx, tx)
	if err != nil {
		return MeasureEnv{}, err
	}
	return MeasureEnv{Period: p, Loc: c.loc, Now: s.Now()}, nil
}

// computeFor calcola e registra i valori di un indicatore per un periodo.
func (s *Service) computeFor(ctx context.Context, tx pgx.Tx, in *IndicatorView, p Period) error {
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
	if _, err := tx.Exec(ctx, `delete from indicator_values where indicator_id::text = $1 and period_start = $2 and breakdown_value is not null`, in.ID, p.Start); err != nil {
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

func (s *Service) putValue(ctx context.Context, tx pgx.Tx, id string, p Period, part *string, num, den, val *float64, status, note string, detail map[string]any) error {
	d, _ := json.Marshal(detail)
	_, err := tx.Exec(ctx, `insert into indicator_values (tenant_id, id, indicator_id, period_start, period_end, breakdown_value, numerator, denominator, value, status, note, detail, computed_at)
		values (app_tenant(), $1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, now())
		on conflict (tenant_id, indicator_id, period_start, (coalesce(breakdown_value, ''))) do update set
		  period_end = excluded.period_end, numerator = excluded.numerator, denominator = excluded.denominator, value = excluded.value,
		  status = excluded.status, note = excluded.note, detail = excluded.detail, computed_at = now()`,
		db.NewID(), id, p.Start, p.storedEnd(), part, num, den, val, status, note, d)
	return err
}

// ComputeByID ricalcola il periodo corrente di un indicatore (anche se non è attivo, per la modifica).
func (s *Service) ComputeByID(ctx context.Context, tx pgx.Tx, id string) error {
	in, err := s.loadIndicator(ctx, tx, id)
	if err != nil {
		return err
	}
	c, err := s.clock(ctx, tx)
	if err != nil {
		return err
	}
	return s.computeFor(ctx, tx, in, periodOf(in.Period, c.today))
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
	c, err := s.clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	if prev, ok := previousPeriod(in.Period, c.today); ok {
		if err := s.computeFor(ctx, tx, in, prev); err != nil {
			return nil, err
		}
	}
	if err := s.computeFor(ctx, tx, in, periodOf(in.Period, c.today)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "report.indicator.compute", EntityType: "indicator", EntityID: in.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"key": in.Key}}); err != nil {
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
	rows, err := d.Owner.Query(ctx, `select id::text from tenants where status = 'active'`)
	if err != nil {
		return 0, err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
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
	c, err := s.clock(ctx, tx)
	if err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `select `+indicatorCols+` from indicators i where i.enabled order by i.created_at, i.key`)
	if err != nil {
		return 0, err
	}
	var list []*IndicatorView
	for rows.Next() {
		in, err := scanIndicator(rows)
		if err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, in)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, in := range list {
		cur := periodOf(in.Period, c.today)
		var last *time.Time
		if err := tx.QueryRow(ctx, `select max(computed_at) from indicator_values where indicator_id::text = $1 and period_start = $2 and breakdown_value is null`, in.ID, cur.Start).Scan(&last); err != nil {
			return n, err
		}
		if prev, ok := previousPeriod(in.Period, c.today); ok {
			var pl *time.Time
			if err := tx.QueryRow(ctx, `select max(computed_at) from indicator_values where indicator_id::text = $1 and period_start = $2 and breakdown_value is null`, in.ID, prev.Start).Scan(&pl); err != nil {
				return n, err
			}
			if pl == nil || pl.Before(time.Date(prev.End.Year(), prev.End.Month(), prev.End.Day(), 0, 0, 0, 0, c.loc)) {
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
