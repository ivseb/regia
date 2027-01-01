package oversight

import (
	"slices"
	"strings"

	"regia/internal/engine"
)

// signalSkip sono i motivi del semaforo che qui hanno già una voce loro, con chi deve muoversi.
var signalSkip = []string{"waiting_gate", "missing_roles", "blocked"}

// judge dà lo stato del progetto e i motivi, dal più urgente.
func (r *record) judge(c clock, steps []placed, waits []Wait) (string, []Reason) {
	state, reasons := Regular, []Reason{}
	add := func(level string, x Reason) {
		if severity[level] > severity[state] {
			state = level
		}
		reasons = append(reasons, x)
	}
	if r.at < 0 {
		return state, reasons
	}
	moving := false
	for _, level := range []string{Stalled, Watch} {
		for _, w := range waits {
			if w.Late == 0 || w.blocking != (level == Stalled) {
				continue
			}
			moving = moving || w.Kind == "passage"
			who := w.Who
			if w.Coordinator {
				who = ""
			}
			add(level, Reason{Code: "wait_" + w.Kind, What: w.What, Who: who, Days: w.Days, Limit: w.Limit})
		}
	}
	if _, late := r.stayNow(c); late > 0 && !moving {
		add(AtRisk, Reason{Code: "phase_over", What: r.phases[r.at].Name, Days: late})
	}
	for _, x := range r.openBehind() {
		add(AtRisk, Reason{Code: "started_open", What: x})
	}
	for _, x := range r.reviews {
		if x.DecidedAt != nil && x.OutcomePolarity != nil && *x.OutcomePolarity == "negative" && x.Mandatory {
			add(AtRisk, Reason{Code: "review_negative", What: x.TypeName})
		}
	}
	r.judgePlan(add)
	r.judgeDuties(steps, add)
	return state, reasons
}

// openBehind sono le valutazioni obbligatorie ancora aperte che andavano chiuse prima di una fase già passata.
func (r *record) openBehind() []string {
	var out []string
	for _, x := range r.reviews {
		if x.Mandatory && x.DecidedAt == nil && r.reviewPhase(x.CreatedAt) < r.at && !slices.Contains(out, x.TypeName) {
			out = append(out, x.TypeName)
		}
	}
	return out
}

// judgePlan porta i motivi del semaforo: gli stessi che si leggono nella panoramica del progetto.
func (r *record) judgePlan(add func(string, Reason)) {
	level := Watch
	switch r.numbers.Signal {
	case "red":
		level = AtRisk
	case "amber":
	default:
		return
	}
	for _, code := range r.numbers.Reasons {
		if !slices.Contains(signalSkip, code) {
			add(level, Reason{Code: "signal_" + code})
		}
	}
}

// judgeDuties raccoglie ciò che manca e non ferma il lavoro: report, documenti, ruoli.
func (r *record) judgeDuties(steps []placed, add func(string, Reason)) {
	documents := 0
	var roles []string
	for _, s := range steps {
		if s.Status != Missed {
			continue
		}
		switch s.Kind {
		case "report":
			add(Watch, Reason{Code: "report_late", Days: s.Late})
		case "document":
			documents++
		case "role":
			roles = append(roles, s.What)
		}
	}
	if documents > 0 {
		add(Watch, Reason{Code: "documents_missing", Count: documents})
	}
	if len(roles) > 0 {
		add(Watch, Reason{Code: "roles_missing", What: strings.Join(roles, ", "), Count: len(roles)})
	}
}

// change confronta lo stato di oggi con quello dell'ultima fotografia. Un progetto che allora c'era e non è nella fotografia
// (chi la prese non lo leggeva) non si confronta.
func change(pt point, id string, el *engine.Element, now string) string {
	if pt.taken.IsZero() {
		return ""
	}
	before, known := pt.states[id]
	switch {
	case !known && el.CreatedAt.After(pt.taken) && now != Regular:
		return ChangeNew
	case !known:
		return ""
	case before == Regular && now != Regular:
		return ChangeNew
	case severity[now] > severity[before]:
		return ChangeWorse
	case before != Regular && now == Regular:
		return ChangeRecovered
	}
	return ""
}

// upcoming è la prossima cosa attesa: la prima fra la prossima milestone e la prima scadenza di chi deve muoversi, o la fase
// che segue.
func (r *record) upcoming(waits []Wait) *Next {
	var next *Next
	if m := r.numbers.NextMilestone; m != nil && m.Date != nil && !m.Restricted {
		next = &Next{Kind: "milestone", What: m.Title, Date: *m.Date}
	}
	for _, w := range waits {
		if w.due != "" && (next == nil || w.due < next.Date) {
			next = &Next{Kind: w.Kind, What: w.What, Date: w.due}
		}
	}
	if next == nil && r.next != nil {
		next = &Next{Kind: "phase", What: r.next.Transition.To}
	}
	return next
}
