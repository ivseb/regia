package status

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
)

// ---------------------------------------------------------------------------
// Confronto tra due report

// Change è una differenza tra due status report: campo, valori di partenza e di arrivo e Trend (better, worse,
// same) per i semafori e i numeri con un verso.
type Change struct {
	Field string `json:"field"`
	Label string `json:"label"`
	From  any    `json:"from"`
	To    any    `json:"to"`
	// Trend: better, worse, same (per i semafori e i numeri con un verso).
	Trend string `json:"trend"`
}

// Comparison è il confronto tra due status report della stessa richiesta: i due report e l'elenco delle
// differenze.
type Comparison struct {
	From    *core.Report `json:"from"`
	To      *core.Report `json:"to"`
	Changes []Change     `json:"changes"`
}

var dimLabels = []struct{ key, label string }{
	{"overall", "Stato generale"}, {"schedule", "Tempi"}, {"cost", "Costi"}, {"scope", "Perimetro"}, {"risk", "Rischi"},
}

// Compare confronta il report id con other (di solito il precedente).
func (s *Service) Compare(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, other string) (*Comparison, error) {
	b, err := s.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if other == "" {
		if b.PrevID == nil {
			return nil, engine.InvalidCode("validation.report.status_no_previous", "with", "non c'è un report precedente da confrontare")
		}
		other = *b.PrevID
	}
	a, err := s.Get(ctx, tx, actor, other)
	if err != nil {
		return nil, err
	}
	if a.ElementID != b.ElementID {
		return nil, engine.InvalidCode("validation.report.status_other_requests", "with", "i report sono di richieste diverse")
	}
	if a.PeriodEnd > b.PeriodEnd {
		a, b = b, a
	}
	return &Comparison{From: a, To: b, Changes: changes(a, b)}, nil
}

func changes(a, b *core.Report) []Change {
	out := []Change{}
	rag := func(r *core.Report, k string) string {
		switch k {
		case "overall":
			return r.Overall
		case "schedule":
			return r.Schedule
		case "cost":
			return r.Cost
		case "scope":
			return r.Scope
		}
		return r.Risk
	}
	for _, d := range dimLabels {
		x, y := rag(a, d.key), rag(b, d.key)
		trend := "same"
		if ragRank[y] < ragRank[x] {
			trend = "better"
		} else if ragRank[y] > ragRank[x] {
			trend = "worse"
		}
		out = append(out, Change{Field: d.key, Label: d.label, From: x, To: y, Trend: trend})
	}
	num := func(field, label string, x, y *float64, higherBetter bool) {
		if x == nil && y == nil {
			return
		}
		trend := "same"
		if x != nil && y != nil && *x != *y {
			if (*y > *x) == higherBetter {
				trend = "better"
			} else {
				trend = "worse"
			}
		}
		out = append(out, Change{Field: field, Label: label, From: x, To: y, Trend: trend})
	}
	f := func(v int) *float64 { x := float64(v); return &x }
	fc := func(v *int64) *float64 {
		if v == nil {
			return nil
		}
		x := float64(*v)
		return &x
	}
	project := a.Data.Project != nil && b.Data.Project != nil
	num("actual_pct", "Lavoro completato (%)", a.Data.Schedule.ActualPct, b.Data.Schedule.ActualPct, true)
	num("planned_pct", "Avanzamento atteso (%)", a.Data.Schedule.PlannedPct, b.Data.Schedule.PlannedPct, true)
	if project {
		num("tasks_late", "Work package in ritardo", f(a.Data.Schedule.TasksLate), f(b.Data.Schedule.TasksLate), false)
	} else {
		num("tasks_late", "Impatti in ritardo", f(a.Data.Schedule.TasksLate), f(b.Data.Schedule.TasksLate), false)
	}
	num("consumption_pct", "Consumo del budget (%)", a.Data.Cost.ConsumptionPct, b.Data.Cost.ConsumptionPct, false)
	num("actual_cents", "Consuntivo", fc(&a.Data.Cost.ActualCents), fc(&b.Data.Cost.ActualCents), false)
	num("approved_cents", "Budget approvato", fc(a.Data.Cost.ApprovedCents), fc(b.Data.Cost.ApprovedCents), true)
	num("cpi", "CPI", a.Data.Cost.CPI, b.Data.Cost.CPI, true)
	num("spi", "SPI", a.Data.Cost.SPI, b.Data.Cost.SPI, true)
	if project {
		pa, pb := a.Data.Project, b.Data.Project
		var va, vb *float64
		if pa.VarianceDays != nil {
			va = f(*pa.VarianceDays)
		}
		if pb.VarianceDays != nil {
			vb = f(*pb.VarianceDays)
		}
		num("variance_days", "Scostamento dalla baseline (giorni)", va, vb, false)
		num("scope_changes", "Voci fuori dalla baseline", f(len(pa.ScopeAdded)+len(pa.ScopeRemoved)), f(len(pb.ScopeAdded)+len(pb.ScopeRemoved)), false)
		num("risks", "Rischi aperti", f(len(pa.Risks)), f(len(pb.Risks)), false)
		return out
	}
	num("reviews_late", "Valutazioni in ritardo", f(len(a.Data.ReviewsLate)), f(len(b.Data.ReviewsLate)), false)
	num("impacts_blocked", "Impatti bloccati", f(len(a.Data.ImpactsBlocked)), f(len(b.Data.ImpactsBlocked)), false)
	return out
}
