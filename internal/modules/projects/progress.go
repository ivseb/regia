package projects

import (
	"time"

	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// setWorkPackageProgress dà al work package l'avanzamento dalla fonte della sua modalità: epic, attività pesate,
// richieste o deliverable del fornitore, valore dichiarato.
func setWorkPackageProgress(it *Item, acts0 []*Item, equal bool) {
	mode := sqlval.Deref(it.Mode)
	switch {
	case mode == ModeAgile && it.epicProgress != nil && it.epicProgress.Total > 0:
		it.Progress, it.ProgressFrom = it.epicProgress.Percent, "epics"
	case mode == ModeWaterfall && len(live(acts0)) > 0:
		acts := live(acts0)
		ws := make([]float64, len(acts))
		vs := make([]float64, len(acts))
		for j, a := range acts {
			ws[j] = valueOr(a.EffortDays, -1)
			vs[j] = a.Progress
		}
		it.Progress, it.ProgressFrom = weighted(vs, fillWeights(ws, equal)), "activities"
	case mode == ModeSupplier && it.claimProgress != nil:
		it.Progress, it.ProgressFrom = *it.claimProgress, "claims"
	case mode == ModeSupplier && it.DeliverablesAccepted > 0:
		it.Progress, it.ProgressFrom = float64(it.DeliverablesAccepted)*100/float64(it.Deliverables), "deliverables"
	case it.declared != nil:
		it.Progress, it.ProgressFrom = *it.declared, "declared"
	default:
		it.Progress, it.ProgressFrom = 0, "none"
	}
	it.Progress = round1(it.Progress)
}

// Avanzamento e numeri del progetto (projects.md §3, «Avanzamento e numeri del progetto»).
//
// Avanzamento di una voce:
//   - work package agile: story chiuse degli epic del team (create_epic); senza epic, la
//     percentuale dichiarata;
//   - work package a cascata: media delle attività pesata sulle stime (pari peso senza stime);
//     senza attività, la percentuale dichiarata;
//   - work package del fornitore: l'ultimo SAL accettato (percentuale complessiva, oppure importi
//     accettati sul valore del contratto); senza SAL, i deliverable accettati sul totale; poi la
//     percentuale dichiarata;
//   - attività: la percentuale dichiarata, storicizzata in ext_plan_progress;
//   - una voce chiusa vale 100, una annullata non conta.
//
// Avanzamento del progetto: media dei work package pesata sul peso impostato a mano, altrimenti
// sulla stima in giorni; un work package senza stima pesa quanto la media delle stime degli
// altri (1 se nessuno ha una stima). Con il metodo «equal» pesano tutti uguale.

func computeItemProgress(p *Plan) {
	activities := map[string][]*Item{}
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind == TypeActivity && it.ParentID != nil {
			activities[*it.ParentID] = append(activities[*it.ParentID], it)
		}
	}
	for i := range p.Items {
		it := &p.Items[i]
		switch {
		case it.StateCategory == "done":
			it.Progress, it.ProgressFrom = 100, "state"
		case it.StateCategory == "cancelled":
			it.Progress, it.ProgressFrom = 0, "state"
		case it.Kind == TypeMilestone:
			it.Progress, it.ProgressFrom = 0, "state"
		case it.Kind == TypeActivity:
			it.Progress, it.ProgressFrom = valueOr(it.declared, 0), "declared"
		}
	}
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != TypeWorkPackage || it.StateCategory == "done" || it.StateCategory == "cancelled" {
			continue
		}
		setWorkPackageProgress(it, activities[it.ID], p.Method == "equal")
	}
}

func live(items []*Item) []*Item {
	out := items[:0:0]
	for _, it := range items {
		if it.StateCategory != "cancelled" {
			out = append(out, it)
		}
	}
	return out
}

func valueOr(v *float64, d float64) float64 {
	if v == nil {
		return d
	}
	return *v
}

// fillWeights sostituisce i pesi mancanti (< 0) con la media degli altri, o 1 se mancano tutti.
func fillWeights(ws []float64, equal bool) []float64 {
	out := make([]float64, len(ws))
	sum, n := 0.0, 0
	for _, w := range ws {
		if w > 0 {
			sum += w
			n++
		}
	}
	avg := 1.0
	if n > 0 {
		avg = sum / float64(n)
	}
	for i, w := range ws {
		switch {
		case equal:
			out[i] = 1
		case w > 0:
			out[i] = w
		default:
			out[i] = avg
		}
	}
	return out
}

func weighted(vs, ws []float64) float64 {
	num, den := 0.0, 0.0
	for i := range vs {
		num += vs[i] * ws[i]
		den += ws[i]
	}
	if den == 0 {
		return 0
	}
	return num / den
}

// wpWeights sono i pesi dei work package non annullati, nell'ordine di Items.
func wpWeights(p *Plan) ([]*Item, []float64) {
	var wps []*Item
	var ws []float64
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != TypeWorkPackage || it.StateCategory == "cancelled" {
			continue
		}
		wps = append(wps, it)
		switch {
		case it.Weight != nil && *it.Weight > 0:
			ws = append(ws, *it.Weight)
		default:
			ws = append(ws, valueOr(it.EffortDays, -1))
		}
	}
	if p.Method == "equal" {
		return wps, fillWeights(ws, true)
	}
	// Il peso manuale vale come stima: la media si fa su tutti i pesi noti.
	return wps, fillWeights(ws, false)
}

// computePhases: inviluppo delle date e avanzamento pesato di ogni fase.
func computePhases(p *Plan) {
	for i := range p.Phases {
		ph := &p.Phases[i]
		var vs, ws []float64
		wps, weights := wpWeights(p)
		for j, it := range wps {
			if it.PhaseID != nil && *it.PhaseID == ph.ID {
				vs = append(vs, it.Progress)
				ws = append(ws, weights[j])
			}
		}
		ph.Progress = round1(weighted(vs, ws))
		for _, it := range p.Items {
			if it.PhaseID == nil || *it.PhaseID != ph.ID || it.Start == nil || it.StateCategory == "cancelled" {
				continue
			}
			if ph.Start == nil || *it.Start < *ph.Start {
				ph.Start = it.Start
			}
			if it.End != nil && (ph.End == nil || *it.End > *ph.End) {
				ph.End = it.End
			}
		}
	}
}

// cost è il costo di riferimento: il forecast, altrimenti l'approvato.
func cost(b *Budget) *int64 {
	if b == nil {
		return nil
	}
	if b.ForecastCents != nil {
		return b.ForecastCents
	}
	return b.ApprovedCents
}

// budgetVariance: di quanto il costo previsto supera (o resta sotto) quello della baseline, in
// percentuale; nil se uno dei due manca, la valuta è diversa o la baseline è a zero.
func budgetVariance(base, cur *Budget) *float64 {
	b, c := cost(base), cost(cur)
	if b == nil || c == nil || *b <= 0 || base.Currency != cur.Currency {
		return nil
	}
	pct := round1(float64(*c-*b) * 100 / float64(*b))
	return &pct
}

// PlannedPct è l'avanzamento atteso alla data: per ogni work package con date, la parte di finestra
// già trascorsa (in giorni lavorativi), pesata come l'avanzamento del progetto. Serve al confronto
// «fatto contro atteso» dello status report; nil senza work package datati.
func PlannedPct(p *Plan, asOf time.Time) *float64 {
	wps, ws := wpWeights(p)
	var num, den float64
	for i, it := range wps {
		st, en := parse(it.Start), parse(it.End)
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
	v := round1(num * 100 / den)
	return &v
}
