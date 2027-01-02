package oversight

import (
	"slices"
	"strings"
	"time"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/oversightsql"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Gruppi di passi di un progetto.
const (
	groupPhase     = "phase"
	groupPlan      = "plan"
	groupDocuments = "documents"
)

// placed è un passo con il posto in cui si mostra: l'indice della fase, o il gruppo del piano.
type placed struct {
	Step
	group string
	phase int
}

// stay è la permanenza in una fase conclusa con un passaggio in avanti.
type stay struct {
	from time.Time
	out  oversightsql.PassagesRow
}

// steps ricava i passi dovuti finora. Ogni controllo e ogni valutazione conta una volta sola.
func (r *record) steps(c clock) []placed {
	var out []placed
	out = append(out, r.gateSteps(c)...)
	out = append(out, r.reviewSteps(c)...)
	out = append(out, r.approvalSteps(c)...)
	out = append(out, r.planSteps(c)...)
	return append(out, r.dutySteps(c)...)
}

// stays sono le ultime uscite in avanti da ogni fase già lasciata; una fase in cui si è tornati indietro non è conclusa.
func (r *record) stays() map[int]stay {
	out := map[int]stay{}
	entered := r.el.CreatedAt
	for _, p := range r.passages {
		from, to := r.phaseIndex(p.FromPhase), r.phaseIndex(p.ToPhase)
		switch {
		case from >= 0 && to > from:
			out[from] = stay{from: entered, out: p}
		case to >= 0:
			for i := range out {
				if i >= to {
					delete(out, i)
				}
			}
		}
		entered = p.CreatedAt
	}
	return out
}

// transition cerca il passaggio del processo da una fase a un'altra.
func (r *record) transition(from int, to string) *engine.Transition {
	if r.flow.W == nil {
		return nil
	}
	state := engine.State{Name: r.phases[from].Name, Category: r.phases[from].Category}
	for _, tr := range r.flow.W.Transitions {
		if strings.EqualFold(tr.To, to) && tr.StartsFrom(state) {
			return &tr
		}
	}
	return nil
}

// aboutReviews dice se un controllo guarda solo le valutazioni: al suo posto si mostrano le valutazioni, una per una.
func (r *record) aboutReviews(g engine.Gate) bool {
	if g.Condition == "" {
		return false
	}
	keys := r.flow.W.Cond(g.Condition).Keys()
	return len(keys) > 0 && !slices.ContainsFunc(keys, func(k string) bool { return !strings.HasSuffix(k, "_assessments") })
}

// gateSteps sono i controlli dei passaggi fatti e del prossimo, con il tempo passato in ogni fase che ha un limite.
func (r *record) gateSteps(c clock) []placed {
	var out []placed
	done := map[string]bool{}
	stays := r.stays()
	for i, ph := range r.phases {
		s, ok := stays[i]
		if !ok {
			continue
		}
		if ph.MaxDays > 0 {
			out = append(out, placed{Step: closedStay(c, ph, s), group: groupPhase, phase: i})
		}
		tr := r.transition(i, s.out.ToPhase)
		if tr == nil {
			continue
		}
		for _, key := range tr.Gates {
			g, found := r.flow.W.Gate(key)
			if !found || r.aboutReviews(g) {
				continue
			}
			step := Step{Kind: "gate", What: g.Name, Status: OnTime}
			if openAt(s.out, g) {
				step.Status, step.Who, step.Reason, step.Date = Skipped, s.out.Who, s.out.Comment, day(s.out.CreatedAt)
			} else if done[key] {
				continue
			}
			done[key] = true
			out = append(out, placed{Step: step, group: groupPhase, phase: i})
		}
	}
	return append(out, r.currentGates(c, done)...)
}

// currentGates sono i controlli del prossimo passaggio per com'è il progetto adesso.
func (r *record) currentGates(c clock, done map[string]bool) []placed {
	var out []placed
	if r.at < 0 || r.next == nil {
		return nil
	}
	if limit := r.phases[r.at].MaxDays; limit > 0 {
		step := Step{Kind: "phase", What: r.phases[r.at].Name, Status: Open, Limit: limit}
		if step.Days, step.Late = r.stayNow(c); step.Late > 0 {
			step.Status = Missed
		}
		out = append(out, placed{Step: step, group: groupPhase, phase: r.at})
	}
	for _, res := range r.next.Gates {
		g, found := r.flow.W.Gate(res.Key)
		if !found || r.aboutReviews(g) {
			continue
		}
		passed := res.Passed && !res.Warning
		if passed && done[res.Key] {
			continue
		}
		step := Step{Kind: "gate", What: g.Name, Status: Open}
		if passed {
			step.Status = OnTime
		}
		out = append(out, placed{Step: step, group: groupPhase, phase: r.at})
	}
	return out
}

// stayNow sono i giorni lavorativi nella fase attuale e quelli oltre il suo limite.
func (r *record) stayNow(c clock) (days, late int) {
	days = c.since(r.enteredAt())
	if r.at >= 0 {
		if limit := r.phases[r.at].MaxDays; limit > 0 && days > limit {
			late = days - limit
		}
	}
	return days, late
}

func closedStay(c clock, ph engine.Phase, s stay) Step {
	step := Step{Kind: "phase", What: ph.Name, Status: OnTime, Limit: ph.MaxDays, Days: c.between(s.from, s.out.CreatedAt), Date: day(s.out.CreatedAt)}
	if step.Days > ph.MaxDays {
		step.Status, step.Late = LateOK, step.Days-ph.MaxDays
	}
	return step
}

// openAt dice se il controllo era aperto quando si è passati. I passaggi di prima che si registrassero le chiavi portano
// solo la frase letta da chi è passato.
func openAt(p oversightsql.PassagesRow, g engine.Gate) bool {
	if !p.Forced {
		return false
	}
	if len(p.OpenGates) > 0 {
		return slices.Contains(p.OpenGates, g.Key)
	}
	return slices.ContainsFunc(p.OpenChecks, func(s string) bool { return s == g.Name || (g.Message != "" && s == g.Message) })
}

// reviewPhase è la fase che non si può lasciare senza la valutazione: la prima, da quando è stata aperta, con un passaggio
// che guarda le valutazioni. Senza un controllo del genere vale la fase in cui è nata.
func (r *record) reviewPhase(created time.Time) int {
	born := r.phaseAt(created)
	for i := max(born, 0); i < len(r.phases); i++ {
		if r.reviewGate(i) != nil {
			return i
		}
	}
	return born
}

// reviewGate è il passaggio in avanti da una fase che guarda le valutazioni; nil se non c'è.
func (r *record) reviewGate(from int) *engine.Transition {
	if r.flow.W == nil {
		return nil
	}
	state := engine.State{Name: r.phases[from].Name, Category: r.phases[from].Category}
	for _, tr := range r.flow.W.Transitions {
		if tr.Back || !tr.StartsFrom(state) || r.phaseIndex(tr.To) <= from {
			continue
		}
		for _, key := range tr.Gates {
			if g, ok := r.flow.W.Gate(key); ok && r.aboutReviews(g) {
				return &tr
			}
		}
	}
	return nil
}

// reviewSteps sono le valutazioni obbligatorie, una per una.
func (r *record) reviewSteps(c clock) []placed {
	var out []placed
	stays := r.stays()
	for _, x := range r.reviews {
		if !x.Mandatory {
			continue
		}
		at := r.reviewPhase(x.CreatedAt)
		step := Step{Kind: "review", What: x.TypeName, Part: x.Part}
		left, passed := stays[at]
		switch {
		case x.DecidedAt != nil:
			step.Status, step.Date, step.Late = OnTime, day(*x.DecidedAt), c.reviewLate(x)
			if step.Late > 0 {
				step.Status = LateOK
			}
		case passed && left.out.Forced:
			step.Status, step.Who, step.Reason, step.Date = Skipped, left.out.Who, left.out.Comment, day(left.out.CreatedAt)
		default:
			r.openStep(&step, r.reviewWait(c, x))
		}
		// Una valutazione aperta prima della fase che la chiede si mostra dove il progetto è adesso.
		if r.at >= 0 && at > r.at {
			at = r.at
		}
		out = append(out, placed{Step: step, group: groupPhase, phase: at})
	}
	return out
}

// openStep copia nel passo ancora da fare chi deve muoversi e da quanto.
func (r *record) openStep(step *Step, w Wait) {
	step.Status, step.Who, step.Coordinator, step.People = Open, w.Who, w.Coordinator, w.People
	step.Days, step.Limit, step.Late = w.Days, w.Limit, w.Late
	if w.Late > 0 {
		step.Status = Missed
	}
}

// reviewLate somma il ritardo di chi ha compilato e quello del team che ha risposto.
func (c clock) reviewLate(x oversightsql.ReviewsRow) int {
	late := 0
	if x.CompileDueOn != nil && x.SubmittedAt != nil {
		late += c.between(*x.CompileDueOn, *x.SubmittedAt)
	}
	if x.DueOn != nil && x.DecidedAt != nil {
		late += c.between(*x.DueOn, *x.DecidedAt)
	}
	return late
}

// approvalSteps sono le approvazioni chieste sul progetto e sulle sue voci; quelle delle fasi del piano stanno con il piano.
func (r *record) approvalSteps(c clock) []placed {
	var out []placed
	for _, a := range r.approvals {
		if a.Subject == subjectPhaseGate {
			continue
		}
		step := Step{Kind: "approval", What: a.Stage}
		if !a.OnProject {
			step.Part = a.Title
		}
		if a.Status == "pending" {
			r.openStep(&step, r.approvalWait(c, a))
		} else {
			c.closeStep(&step, a.ClosedAt, a.DueAt)
		}
		out = append(out, placed{Step: step, group: groupPhase, phase: r.phaseAt(a.RequestedAt)})
	}
	return out
}

// closeStep segna com'è andata una cosa conclusa che aveva una scadenza.
func (c clock) closeStep(step *Step, closed, due *time.Time) {
	step.Status = OnTime
	if closed == nil {
		return
	}
	step.Date = day(*closed)
	if d := dueDay(due); d != nil {
		if step.Late = c.between(*d, *closed); step.Late > 0 {
			step.Status = LateOK
		}
	}
}

// planSteps sono le approvazioni delle fasi del piano e i documenti che il piano documentale chiede.
func (r *record) planSteps(c clock) []placed {
	var out []placed
	for _, g := range r.gates {
		step := Step{Kind: "plan_gate", What: g.Name}
		switch {
		case g.Waiver != "":
			step.Status, step.Who, step.Reason = Skipped, g.RequestedBy, g.Waiver
			if g.RequestedAt != nil {
				step.Date = day(*g.RequestedAt)
			}
		case g.GateStatus == "approved":
			c.closeStep(&step, g.ClosedAt, g.DueAt)
		default:
			step.Status = Open
			if i := slices.IndexFunc(r.approvals, func(a oversightsql.ApprovalsRow) bool { return a.ID == sqlval.Deref(g.RequestID) }); i >= 0 {
				r.openStep(&step, r.approvalWait(c, r.approvals[i]))
			}
		}
		out = append(out, placed{Step: step, group: groupPlan})
	}
	for _, d := range r.documents {
		step := Step{Kind: "document", What: d.Title, Part: d.Phase, Status: Open}
		switch {
		case d.Approved:
			step.Status = OnTime
		case d.PhaseOver:
			step.Status = Missed
		case d.PhaseLater:
			continue
		}
		out = append(out, placed{Step: step, group: groupDocuments})
	}
	return out
}

// dutySteps sono gli impegni della fase in cui il progetto si trova: il report di stato e i ruoli obbligatori.
func (r *record) dutySteps(c clock) []placed {
	if r.at < 0 {
		return nil
	}
	var out []placed
	if rep := r.report; rep != nil && rep.NextDue != nil && rep.Frequency != "off" && r.el.StateCategory == "in_progress" {
		step := Step{Kind: "report", What: rep.Frequency, Coordinator: true, Status: Open}
		if rep.LastSent != nil {
			step.Status, step.Date = OnTime, day(*rep.LastSent)
		}
		if late := c.since(*rep.NextDue); late > 0 {
			step.Status, step.Late = Missed, late
		}
		out = append(out, placed{Step: step, group: groupPhase, phase: r.at})
	}
	for _, role := range r.numbers.MissingRoles {
		step := Step{Kind: "role", What: role.Name, Status: Missed}
		if r.at == 0 { // appena nato: c'è ancora il tempo della prima fase
			if _, late := r.stayNow(c); late == 0 {
				step.Status = Open
			}
		}
		out = append(out, placed{Step: step, group: groupPhase, phase: r.at})
	}
	return out
}

// count conta i passi per com'è andata: dovuti sono tutti tranne quelli ancora nei termini.
func count(steps []placed) Counts {
	var n Counts
	for _, s := range steps {
		switch s.Status {
		case OnTime:
			n.OnTime++
		case LateOK:
			n.Late++
		case Skipped:
			n.Skipped++
		case Missed:
			n.Missed++
		default:
			continue
		}
		n.Due++
	}
	return n
}

// day scrive un momento come giorno.
func day(t time.Time) string { return calendar.Day(t).Format(time.DateOnly) }

// dueDay è l'ultimo giorno utile di una scadenza scritta come la mezzanotte che lo chiude.
func dueDay(due *time.Time) *time.Time {
	if due == nil {
		return nil
	}
	d := calendar.Day(due.Add(-time.Second))
	return &d
}
