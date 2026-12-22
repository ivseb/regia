package numbers

import (
	"time"

	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/calendar"
)

// Cost è il costo di riferimento: il forecast, altrimenti l'approvato.
func Cost(b *core.Budget) *int64 {
	if b == nil {
		return nil
	}
	if b.ForecastCents != nil {
		return b.ForecastCents
	}
	return b.ApprovedCents
}

// BudgetVariance: di quanto il costo previsto supera (o resta sotto) quello della baseline, in
// percentuale; nil se uno dei due manca, la valuta è diversa o la baseline è a zero.
func BudgetVariance(base, cur *core.Budget) *float64 {
	b, c := Cost(base), Cost(cur)
	if b == nil || c == nil || *b <= 0 || base.Currency != cur.Currency {
		return nil
	}
	pct := plan.Round1(float64(*c-*b) * 100 / float64(*b))
	return &pct
}

// PlannedPct è l'avanzamento atteso alla data: per ogni work package con date, la parte di finestra
// già trascorsa (in giorni lavorativi), pesata come l'avanzamento del progetto. Serve al confronto
// «fatto contro atteso» dello status report; nil senza work package datati.
func PlannedPct(p *core.Plan, asOf time.Time) *float64 {
	wps, ws := plan.WpWeights(p)
	var num, den float64
	for i, it := range wps {
		st, en := plan.Parse(it.Start), plan.Parse(it.End)
		if st == nil || en == nil {
			continue
		}
		den += ws[i]
		switch {
		case asOf.After(*en):
			num += ws[i]
		case !asOf.Before(*st):
			all := float64(calendar.Workdays(*st, *en))
			if all < 1 {
				all = 1
			}
			f := float64(calendar.Workdays(*st, asOf)) / all
			if f > 1 {
				f = 1
			}
			num += ws[i] * f
		}
	}
	if den == 0 {
		return nil
	}
	v := plan.Round1(num * 100 / den)
	return &v
}
