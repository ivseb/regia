package numbers

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/modules/projects/plan"
)

// Summary è un progetto nell'elenco, con i numeri principali (gli stessi della Panoramica).
type Summary struct {
	GateHeld      bool          `json:"gate_held,omitempty"`
	Coordinators  string        `json:"coordinators,omitempty"`
	ID            string        `json:"id"`
	Key           string        `json:"key"`
	Title         string        `json:"title"`
	State         string        `json:"state"`
	StateCategory string        `json:"state_category"`
	Template      string        `json:"template"`
	PM            *string       `json:"project_manager"`
	Requests      int           `json:"requests"`
	Progress      float64       `json:"progress"`
	Signal        string        `json:"signal"`
	Start         *string       `json:"start"`
	End           *string       `json:"end"`
	WorkPackages  int           `json:"work_packages"`
	NextMilestone *core.ItemRef `json:"next_milestone"`
	Late          int           `json:"late"`
	// Cancelli di fase in approvazione: quanti e da quanti giorni aspetta il più vecchio.
	GatesWaiting    int `json:"gates_waiting,omitempty"`
	GateWaitingDays int `json:"gate_waiting_days,omitempty"`
	// Report: il semaforo dell'ultimo status report inviato (green, amber, red); lo scrive il responsabile.
	Report string `json:"report,omitempty"`
}

// ListQuery sono i filtri e la pagina dell'elenco dei progetti.
type ListQuery struct {
	IncludeClosed bool
	Text          string
	// Area: il programma scelto nella testata (vuoto = tutti).
	Area string
	// Attention: solo i progetti con il semaforo giallo o rosso; Held: solo quelli con parti ferme a un cancello.
	Attention, Held bool
	// Sort: una delle colonne di listColumns; vuoto, i più recenti prima.
	Sort          string
	Desc          bool
	Limit, Offset int
}

// ListResult è una pagina dell'elenco: Total sono i progetti che passano i filtri, in tutte le pagine.
type ListResult struct {
	Items []Summary
	More  bool
	Total int
}

// ListPage elenca i progetti nell'ordine chiesto. Ogni filtro vale prima di tagliare la pagina.
func (s *Service) ListPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, q ListQuery) (*ListResult, error) {
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	if _, ok := listColumns[q.Sort]; q.Sort != "" && !ok {
		return nil, engine.InvalidValue("sort", "ordinamento sconosciuto: %s", q.Sort)
	}
	scope, err := engine.ProgramItems(ctx, tx, actor, q.Area)
	if err != nil {
		return nil, err
	}
	hidden, err := s.Eng.HiddenSpaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if hidden == nil {
		hidden = []string{}
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return nil, err
	}
	params := projectsql.ListIDsParams{Hidden: hidden, Scope: scope, FilterText: q.Text, Roles: roles, IncludeClosed: q.IncludeClosed}
	// Semaforo, avanzamento, ritardi e parti ferme si calcolano qui dal piano, non nell'SQL: per filtrarli o metterli
	// in ordine si leggono tutti i progetti.
	computed := q.Attention || q.Held || q.Sort != ""
	if !computed {
		size := int64(q.Limit)
		params.PageSize, params.PageOffset = &size, int64(q.Offset)
	}
	rows, err := projectsql.New(tx).ListIDs(ctx, params)
	if err != nil {
		return nil, err
	}
	ids, total := make([]string, len(rows)), 0
	for i, r := range rows {
		ids[i], total = r.ID, int(r.Total)
	}
	items, err := s.projectSummaries(ctx, tx, actor, ids, roles)
	if err != nil {
		return nil, err
	}
	if computed {
		items = slices.DeleteFunc(items, func(x Summary) bool {
			return q.Held && !x.GateHeld || q.Attention && x.Signal != "amber" && x.Signal != "red"
		})
		sortList(items, q.Sort, q.Desc)
		total = len(items)
		from := min(q.Offset, total)
		items = items[from:min(from+q.Limit, total)]
	}
	return &ListResult{Items: items, More: q.Offset+q.Limit < total, Total: total}, nil
}

func (s *Service) projectSummaries(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids, roles []string) ([]Summary, error) {
	out := make([]Summary, 0, len(ids))
	els, err := s.ReadableProjects(ctx, tx, actor, ids)
	if err != nil {
		return nil, err
	}
	plans, err := s.LoadPlans(ctx, tx, els)
	if err != nil {
		return nil, err
	}
	numbers, err := s.NumbersOfEach(ctx, tx, actor, plans, false)
	if err != nil {
		return nil, err
	}
	rd := s.Reader(actor)
	var next []string
	for _, n := range numbers {
		if n.NextMilestone != nil {
			next = append(next, n.NextMilestone.ID)
		}
	}
	if err := rd.Load(ctx, tx, next); err != nil {
		return nil, err
	}
	for i, el := range els {
		p, n := plans[i], numbers[i]
		// Nell'elenco serve solo il titolo della prossima milestone: si controlla quella, non tutto il piano.
		if nm := n.NextMilestone; nm != nil {
			ok, err := rd.Can(ctx, tx, nm.ID)
			if err != nil {
				return nil, err
			}
			if !ok {
				nm.Title, nm.Team, nm.Restricted = "", nil, true
			}
		}
		sm := Summary{ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, StateCategory: el.StateCategory,
			Template: p.Project.Template, Requests: len(p.Project.Requests), Progress: n.Progress, Signal: n.Signal, GateHeld: slices.Contains(n.Reasons, "waiting_gate"),
			Start: n.Start, End: n.End, WorkPackages: n.WorkPackages, NextMilestone: n.NextMilestone, Late: len(n.Late)}
		if sm.Start == nil {
			sm.Start, sm.End = p.Project.Start, p.Project.End
		}
		for _, ph := range p.Phases {
			if ph.GateEnabled && ph.GateStatus == "pending" {
				sm.GatesWaiting++
				if ph.GateSince != nil {
					sm.GateWaitingDays = max(sm.GateWaitingDays, int(time.Since(*ph.GateSince).Hours()/24))
				}
			}
		}
		// Chiuso o annullato: il semaforo, i ritardi e i cancelli in attesa non dicono più niente.
		if el.StateCategory == "done" || el.StateCategory == "cancelled" {
			sm.Signal, sm.Late, sm.GatesWaiting, sm.GateWaitingDays = "none", 0, 0, 0
		}
		out = append(out, sm)
	}
	return out, addLeads(ctx, tx, out, roles)
}

// addLeads completa le righe con chi guida il progetto e con l'esito dell'ultimo report. Si distingue il ruolo formale
// di PM dagli altri ruoli abilitati a pianificare.
func addLeads(ctx context.Context, tx pgx.Tx, list []Summary, roles []string) error {
	if len(list) == 0 {
		return nil
	}
	ids, byID := make([]string, len(list)), make(map[string]*Summary, len(list))
	for i := range list {
		ids[i], byID[list[i].ID] = list[i].ID, &list[i]
	}
	queries := projectsql.New(tx)
	leads, err := queries.ProjectLeads(ctx, projectsql.ProjectLeadsParams{ProjectIds: ids, Roles: roles})
	if err != nil {
		return err
	}
	for _, l := range leads {
		sm := byID[l.ProjectID]
		if l.HasManager {
			sm.PM = &l.Manager
		}
		sm.Coordinators = l.Coordinators
	}
	reports, err := queries.LatestReports(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range reports {
		byID[r.ProjectID].Report = r.Overall
	}
	return nil
}

// RequestProjectRef è un progetto della richiesta.
type RequestProjectRef struct {
	core.Ref
	// Cancelled: la richiesta non lo presenta più come un progetto che la porta avanti.
	Cancelled bool `json:"cancelled"`
}

// RequestProjects sono i progetti della richiesta che chi guarda può leggere, con le azioni che può fare.
type RequestProjects struct {
	// Project: il primo dell'elenco, per chi lavora su un progetto solo.
	Project   *RequestProjectRef  `json:"project"`
	Projects  []RequestProjectRef `json:"projects"`
	Approved  bool                `json:"approved"`
	Cancelled bool                `json:"cancelled"`
	CanCreate bool                `json:"can_create"`
	CanAdd    bool                `json:"can_add"`

	// linked: la richiesta ha un progetto, anche se chi guarda non lo legge.
	linked bool
}

// ProjectsOfRequest elenca i progetti della richiesta: prima quelli non annullati, a partire da quello che ne porta
// budget e interventi.
func (s *Service) ProjectsOfRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestRef string) (*RequestProjects, error) {
	req, err := s.Eng.Get(ctx, tx, actor, requestRef)
	if err != nil {
		return nil, err
	}
	out := &RequestProjects{Projects: []RequestProjectRef{}}
	if req.TypeKey != core.RequestType {
		return out, nil
	}
	if out.Approved, err = plan.RequestApproved(ctx, tx, req); err != nil {
		return nil, err
	}
	rows, err := projectsql.New(tx).ProjectsOfRequest(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	out.linked = len(rows) > 0
	for _, r := range rows {
		ok, err := s.Eng.CanRead(ctx, tx, actor, r.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out.Projects = append(out.Projects, RequestProjectRef{Ref: core.Ref{ID: r.ID, Key: r.Ref, Title: r.Title}, Cancelled: r.Cancelled})
		}
	}
	if len(out.Projects) > 0 {
		out.Project = &out.Projects[0]
		out.Cancelled = out.Project.Cancelled
	}
	if !out.Approved || req.StateCategory == "done" {
		return out, nil
	}
	can, err := plan.CanCreateFromRequest(ctx, tx, actor, req)
	if err != nil {
		return nil, err
	}
	out.CanCreate = can && !out.linked
	out.CanAdd = can && out.Project != nil && !out.Cancelled
	return out, nil
}

// ProjectOfRequest restituisce il primo progetto della richiesta (nil se non c'è o se non si può leggere) e se la
// richiesta è già diventata, o può diventare, un progetto.
func (s *Service) ProjectOfRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestRef string) (*core.Ref, bool, error) {
	out, err := s.ProjectsOfRequest(ctx, tx, actor, requestRef)
	if err != nil {
		return nil, false, err
	}
	if out.Project == nil {
		return nil, out.Approved || out.linked, nil
	}
	return &out.Project.Ref, true, nil
}
