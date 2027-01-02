package oversight

import (
	"slices"
	"strings"
	"time"

	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/oversightsql"
	"regia/internal/platform/calendar"
)

const subjectPhaseGate = core.SubjectPhaseGate

// waits sono le cose che qualcuno deve fare adesso. Un progetto fuori dal percorso (sospeso, annullato) non aspetta nessuno.
func (r *record) waits(c clock) []Wait {
	if r.at < 0 || r.el.StateCategory == "done" || r.el.StateCategory == "cancelled" {
		return nil
	}
	var out []Wait
	for _, x := range r.reviews {
		if x.DecidedAt == nil {
			out = append(out, r.reviewWait(c, x))
		}
	}
	for _, a := range r.approvals {
		if a.Status == "pending" {
			out = append(out, r.approvalWait(c, a))
		}
	}
	// Chi deve far avanzare il progetto si cerca solo quando non si aspetta già qualcun altro.
	if !slices.ContainsFunc(out, func(w Wait) bool { return w.blocking }) {
		if w := r.passageWait(c); w != nil {
			out = append(out, *w)
		}
	}
	for i := range out {
		out[i].ProjectID = r.el.ID
		if out[i].Late == 0 {
			out[i].People = nil
		}
	}
	return out
}

// reviewWait dice chi deve muoversi su una valutazione aperta: chi la compila, poi il team che risponde.
func (r *record) reviewWait(c clock, x oversightsql.ReviewsRow) Wait {
	w := Wait{Kind: "review", ID: x.ID, What: x.TypeName, Part: x.Part, Who: x.Team, blocking: x.Mandatory}
	start, due, limit := x.CreatedAt, x.DueOn, int(x.SlaDays)
	if x.Stage == "submitted" || x.Stage == "exam" {
		if x.SubmittedAt != nil {
			start = *x.SubmittedAt
		}
		if x.Lead != "" {
			w.People = []string{x.Lead}
		}
	} else {
		w.Kind, w.Who, w.People = "compile", "", x.Compilers
		w.Coordinator = len(x.Compilers) == 0 || r.isCoordinator(x.Compilers)
		if w.Coordinator && len(x.Compilers) == 0 {
			w.People = names(r.coordinators())
		}
		due, limit = x.CompileDueOn, 0
		if x.CompileDays != nil {
			limit = int(*x.CompileDays)
		}
	}
	w.measure(c.termOf(start, due, limit), due)
	if at := r.reviewPhase(x.CreatedAt); x.Mandatory && at >= 0 && at >= r.at {
		if tr := r.reviewGate(at); tr != nil {
			w.Holds = tr.To
		}
	}
	return w
}

// approvalWait dice chi deve decidere un'approvazione aperta. Ferma il progetto quella sul progetto stesso o su una fase del
// piano; quella su una sua voce no.
func (r *record) approvalWait(c clock, a oversightsql.ApprovalsRow) Wait {
	w := Wait{Kind: "approval", ID: a.ID, What: a.Stage, Who: a.Team, People: a.People, blocking: a.OnProject}
	if !a.OnProject {
		w.Part = a.Title
	}
	due := dueDay(a.DueAt)
	w.measure(c.termOf(a.RequestedAt, due, 0), due)
	return w
}

// passageWait dice chi deve far avanzare il progetto: i ruoli del passaggio se i controlli sono a posto, chi lo coordina se
// manca ancora qualcosa. Senza un limite di permanenza e con i controlli aperti è il lavoro normale della fase, non un'attesa.
func (r *record) passageWait(c clock) *Wait {
	if r.next == nil {
		return nil
	}
	ready := true
	for _, g := range r.next.Gates {
		ready = ready && g.Passed && !g.Warning
	}
	limit := r.phases[r.at].MaxDays
	if !ready && limit == 0 {
		return nil
	}
	tr := r.next.Transition
	w := Wait{Kind: "passage", ID: r.el.ID, What: tr.Label, Holds: tr.To, blocking: true}
	roles := tr.Roles
	if !ready || len(roles) == 0 || slices.ContainsFunc(roles, func(k string) bool { return slices.Contains(r.planners, k) }) {
		w.Coordinator, w.People = true, names(r.coordinators())
	} else {
		w.Who, w.People = r.holdersOf(roles)
	}
	days, late := r.stayNow(c)
	w.Days, w.Limit, w.Late = days, limit, late
	return &w
}

// holdersOf sono i nomi dei ruoli e le persone che li hanno sul progetto.
func (r *record) holdersOf(roles []string) (who string, people []string) {
	var labels []string
	for _, k := range roles {
		if n := r.roles[k]; n != "" {
			labels = append(labels, n)
		}
	}
	for _, h := range r.holders {
		if h.Name != "" && slices.Contains(roles, h.RoleKey) && !slices.Contains(people, h.Name) {
			people = append(people, h.Name)
		}
	}
	return strings.Join(labels, ", "), people
}

func (w *Wait) measure(t term, due *time.Time) {
	w.Days, w.Limit, w.Late = t.days, t.limit, t.late
	if due != nil {
		w.due = calendar.Day(*due).Format(time.DateOnly)
	}
}

func names(list []Named) []string {
	out := make([]string, 0, len(list))
	for _, n := range list {
		out = append(out, n.Name)
	}
	return out
}
