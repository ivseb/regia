package plan

import (
	"regia/internal/modules/projects/core"
	"regia/internal/platform/sqlval"
)

// setWorkPackageProgress dà al work package l'avanzamento dalla fonte della sua modalità: epic, attività pesate,
// richieste o deliverable del fornitore, valore dichiarato.
func setWorkPackageProgress(it *core.Item, acts0 []*core.Item, equal bool) {
	mode := sqlval.Deref(it.Mode)
	switch {
	case mode == core.ModeAgile && it.EpicProgress != nil && it.EpicProgress.Total > 0:
		it.Progress, it.ProgressFrom = it.EpicProgress.Percent, "epics"
	case mode == core.ModeWaterfall && len(live(acts0)) > 0:
		acts := live(acts0)
		ws := make([]float64, len(acts))
		vs := make([]float64, len(acts))
		for j, a := range acts {
			ws[j] = valueOr(a.EffortDays, -1)
			vs[j] = a.Progress
		}
		it.Progress, it.ProgressFrom = Weighted(vs, fillWeights(ws, equal)), "activities"
	case mode == core.ModeSupplier && it.ClaimProgress != nil:
		it.Progress, it.ProgressFrom = *it.ClaimProgress, "claims"
	case mode == core.ModeSupplier && it.DeliverablesAccepted > 0:
		it.Progress, it.ProgressFrom = float64(it.DeliverablesAccepted)*100/float64(it.Deliverables), "deliverables"
	case it.Declared != nil:
		it.Progress, it.ProgressFrom = *it.Declared, "declared"
	default:
		it.Progress, it.ProgressFrom = 0, "none"
	}
	it.Progress = Round1(it.Progress)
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

func computeItemProgress(p *core.Plan) {
	activities := map[string][]*core.Item{}
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind == core.TypeActivity && it.ParentID != nil {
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
		case it.Kind == core.TypeMilestone:
			it.Progress, it.ProgressFrom = 0, "state"
		case it.Kind == core.TypeActivity:
			it.Progress, it.ProgressFrom = valueOr(it.Declared, 0), "declared"
		}
	}
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != core.TypeWorkPackage || it.StateCategory == "done" || it.StateCategory == "cancelled" {
			continue
		}
		setWorkPackageProgress(it, activities[it.ID], p.Method == "equal")
	}
}

func live(items []*core.Item) []*core.Item {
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

// Weighted è la media dei valori pesata sui pesi; zero se i pesi sono nulli.
func Weighted(vs, ws []float64) float64 {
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

// WpWeights sono i pesi dei work package non annullati, nell'ordine di Items.
func WpWeights(p *core.Plan) ([]*core.Item, []float64) {
	var wps []*core.Item
	var ws []float64
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != core.TypeWorkPackage || it.StateCategory == "cancelled" {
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
func computePhases(p *core.Plan) {
	for i := range p.Phases {
		ph := &p.Phases[i]
		var vs, ws []float64
		wps, weights := WpWeights(p)
		for j, it := range wps {
			if it.PhaseID != nil && *it.PhaseID == ph.ID {
				vs = append(vs, it.Progress)
				ws = append(ws, weights[j])
			}
		}
		ph.Progress = Round1(Weighted(vs, ws))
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
