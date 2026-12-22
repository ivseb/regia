package projects

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/modules/work"
	"regia/internal/platform/sqlval"
)

// Head è il progetto in testa al piano.
type Head struct {
	ID            string       `json:"id"`
	Key           string       `json:"key"`
	Title         string       `json:"title"`
	State         string       `json:"state"`
	StateCategory string       `json:"state_category"`
	Template      string       `json:"template"`
	Start         *string      `json:"start"`
	End           *string      `json:"end"`
	Requests      []RequestRef `json:"requests"`
	// Deadline: la scadenza scritta sul progetto; nil se il progetto non ne ha una sua.
	Deadline *string `json:"deadline"`
	// Target: la scadenza che vale. Quella del progetto, se c'è; altrimenti la scadenza normativa
	// (o, senza, la data desiderata) più vicina delle richieste.
	Target     *string `json:"target"`
	TargetKind string  `json:"target_kind"` // project | regulatory | desired | ""
	// RequestTarget: la scadenza che verrebbe dalle richieste (anche quando il progetto ne ha una sua),
	// per proporla come valore predefinito e per confrontarla (coerenza).
	RequestTarget     *string `json:"request_target"`
	RequestTargetKind string  `json:"request_target_kind"` // regulatory | desired | ""
	Program           *Ref    `json:"program"`
}

// RequestRef è una richiesta confluita nel progetto.
type RequestRef struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"`
	// Restricted: richiesta che l'attore non può leggere (senza titolo né stato).
	Restricted bool `json:"restricted,omitempty"`
}

// Ref è un riferimento leggibile.
type Ref struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// Phase è una fase del piano, con le date dell'inviluppo delle sue voci.
type Phase struct {
	GateStep         int             `json:"gate_step,omitempty"`
	GateSteps        int             `json:"gate_steps,omitempty"`
	GateContext      string          `json:"gate_context,omitempty"`
	ChangeAuthorized bool            `json:"change_authorized,omitempty"`
	Route            *approval.Route `json:"route,omitempty"`
	Waiver           string          `json:"waiver,omitempty"`
	StructureLocked  bool            `json:"structure_locked,omitempty"`
	NoMandate        bool            `json:"no_mandate,omitempty"`
	Frozen           bool            `json:"frozen,omitempty"`
	Administrative   bool            `json:"administrative,omitempty"`
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Ordinal          int             `json:"ordinal"`
	GateEnabled      bool            `json:"gate_enabled"`
	GateStatus       string          `json:"gate_status"` // open | pending | approved | rejected
	GateRequestID    *string         `json:"gate_request_id"`
	// Chi decide il cancello: gli approvatori in attesa (in approvazione); chi ha deciso, quando e con
	// quale commento (approvato o respinto); l’iter effettivo (da chiedere).
	GateDeciders  []string   `json:"gate_deciders"`
	GateDecidedBy *string    `json:"gate_decided_by,omitempty"`
	GateDecidedAt *time.Time `json:"gate_decided_at,omitempty"`
	GateComment   string     `json:"gate_comment,omitempty"`
	GateSponsors  []string   `json:"gate_sponsors,omitempty"`
	// Cancello nato dal modello del piano: spegnerlo chiede una motivazione.
	GateFromModel bool `json:"gate_from_model,omitempty"`
	// In approvazione: da quando aspetta, l'organo che decide (se c'è) con chi ne fa parte e la prossima seduta
	// su cui il progetto è all'ordine del giorno.
	GateSince       *time.Time `json:"gate_since,omitempty"`
	GateBody        string     `json:"gate_body,omitempty"`
	GateBodyMembers []string   `json:"gate_body_members,omitempty"`
	GateMeetingAt   *time.Time `json:"gate_meeting_at,omitempty"`
	Start           *string    `json:"start"`
	End             *string    `json:"end"`
	Progress        float64    `json:"progress"`
}

// Item è una voce del piano: work package, attività o milestone.
type Item struct {
	ID            string         `json:"id"`
	Key           string         `json:"key"`
	Title         string         `json:"title"`
	Kind          string         `json:"kind"` // work_package | plan_activity | milestone
	PhaseID       *string        `json:"phase_id"`
	ParentID      *string        `json:"parent_id"` // work package dell'attività (o della milestone)
	State         string         `json:"state"`
	StateCategory string         `json:"state_category"`
	Start         *string        `json:"start"`
	End           *string        `json:"end"`
	Mode          *string        `json:"delivery_mode"`
	TeamID        *string        `json:"team_id"`
	Team          *string        `json:"team"`
	ApplicationID *string        `json:"application_id"`
	Application   *string        `json:"application"`
	SupplierID    *string        `json:"supplier_id"`
	Supplier      *string        `json:"supplier"`
	AssigneeID    *string        `json:"assignee_id"`
	Assignee      *string        `json:"assignee"`
	EffortDays    *float64       `json:"estimate_effort_days"`
	Weight        *float64       `json:"weight"`
	Contractual   bool           `json:"contractual"`
	Impact        *Ref           `json:"impact"`
	Epics         []Ref          `json:"epics"`
	Deps          []planning.Dep `json:"deps"`
	Progress      float64        `json:"progress"`        // 0..100
	ProgressFrom  string         `json:"progress_source"` // epics | activities | declared | state | none
	Capacity      float64        `json:"team_capacity"`
	// Baseline in vigore: date della voce nella baseline e scostamento della fine in
	// giorni lavorativi (positivo = più tardi). InBaseline è falso per le voci nate dopo.
	InBaseline    bool    `json:"in_baseline"`
	BaselineStart *string `json:"baseline_start"`
	BaselineEnd   *string `json:"baseline_end"`
	VarianceDays  *int    `json:"variance_days"`
	// Fornitore: il contatto del fornitore dichiara i SAL (supplier_updates); SAL da
	// accettare, deliverable non annullati e accettati.
	SupplierUpdates      bool `json:"supplier_updates"`
	ClaimsPending        int  `json:"claims_pending"`
	Deliverables         int  `json:"deliverables"`
	DeliverablesAccepted int  `json:"deliverables_accepted"`
	// Conflicts: altri progetti che toccano la stessa applicazione nello stesso periodo.
	Conflicts []Conflict `json:"conflicts,omitempty"`
	// Restricted: l'attore non può leggere la voce; restano date, avanzamento e dipendenze.
	Restricted    bool           `json:"restricted,omitempty"`
	Declared      *float64 `json:"-"`       // ultima percentuale dichiarata (work package senza epic)
	EpicProgress  *work.Progress `json:"-"` // avanzamento degli epic (work package agile)
	ClaimProgress *float64 `json:"-"`       // avanzamento dai SAL accettati (work package del fornitore)
}

// Plan è il piano del progetto.
type Plan struct {
	Project Head    `json:"project"`
	Phases  []Phase `json:"phases"`
	Items   []Item  `json:"items"`
	CanEdit bool    `json:"can_edit"`
	// CanAskChange: chi pianifica il progetto e chi segue una delle sue parti può chiedere una variazione.
	CanAskChange bool `json:"can_ask_change"`
	// Method: metodo di avanzamento del tenant (weighted_estimate | equal).
	Method string `json:"progress_method"`
	// Baseline in vigore (nil se il piano non ne ha) e tolleranze del progetto.
	Baseline  *BaselineHead `json:"baseline"`
	Tolerance Tolerance     `json:"tolerance"`
	// ProjectTolerance: le tolleranze proprie del progetto (nil = quelle del tenant), e se l'attore
	// può cambiarle.
	ProjectTolerance ProjectTolerance `json:"project_tolerance"`
	CanEditTolerance bool             `json:"can_edit_tolerance"`
	// Dipendenze tra progetti: da milestone di altri progetti (External) e di altri
	// progetti dalle milestone di questo (Dependents).
	External   []CrossDep `json:"external"`
	Dependents []CrossDep `json:"dependents"`
}

// ProjectTolerance sono le tolleranze del singolo progetto: nil vuol dire quella del tenant.
type ProjectTolerance struct {
	Days      *int     `json:"days"`
	BudgetPct *float64 `json:"budget_pct"`
}

// BaselineHead è la baseline in vigore, senza le voci.
type BaselineHead struct {
	ID        string  `json:"id"`
	Number    int     `json:"number"`
	Start     *string `json:"start"`
	End       *string `json:"end"`
	CreatedAt string  `json:"created_at"`
	CreatedBy *string `json:"created_by"`
	// Budget della baseline: lo vede solo chi vede il budget del progetto (numbersOf).
	Budget *Budget `json:"-"`
	// scope: work package e milestone della baseline (scostamento di perimetro).
	Scope []BaselineItem `json:"-"`
}

// Tolerance sono le tolleranze del progetto: quelle del tenant, se il progetto non ne ha di sue.
type Tolerance struct {
	Days      int     `json:"days"`
	BudgetPct float64 `json:"budget_pct"`
}

func DateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.DateOnly)
	return &s
}

func Today() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }

// GetPlan restituisce il piano del progetto.
func (s *Service) GetPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Plan, error) {
	el, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	p, err := s.LoadPlan(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	if err := s.OpenGateBody(ctx, tx, actor, el, p); err != nil {
		return nil, err
	}
	if err := s.LimitPlan(ctx, tx, actor, p, nil); err != nil {
		return nil, err
	}
	if p.CanEdit, err = CanPlan(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	if p.CanAskChange = p.CanEdit; !p.CanAskChange {
		if p.CanAskChange, err = FollowsAPart(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
	}
	if p.CanEditTolerance, err = CanEditTolerance(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	return p, nil
}

// LoadPlanByItem carica il piano del progetto di una voce (nil se non è una voce di piano).
func (s *Service) LoadPlanByItem(ctx context.Context, tx pgx.Tx, itemID string) (*Plan, error) {
	projectID, err := itemssql.New(tx).PlanByItem(ctx, &itemID)
	if errors.Is(err, pgx.ErrNoRows) || projectID == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	el, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, projectID)
	if err != nil {
		return nil, err
	}
	return s.LoadPlan(ctx, tx, el)
}

// ItemProject restituisce il progetto della voce e il tipo di voce.
func ItemProject(ctx context.Context, tx pgx.Tx, itemID string) (string, string, error) {
	item, err := itemssql.New(tx).ItemProject(ctx, &itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", engine.ErrNotFound
	}
	return item.ProjectID, item.Kind, err
}

func loadPlanHead(ctx context.Context, q *itemssql.Queries, p *Plan) error {
	h := &p.Project
	details, err := q.ProjectDetails(ctx, h.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		details.Template = "mixed"
	} else if err != nil {
		return err
	}
	h.Template, h.Deadline = details.Template, DateStr(details.Deadline)
	if details.ToleranceDays != nil {
		p.Tolerance.Days = int(*details.ToleranceDays)
		p.ProjectTolerance.Days = new(p.Tolerance.Days)
	}
	if details.ToleranceBudgetPct != nil {
		p.Tolerance.BudgetPct = *details.ToleranceBudgetPct
		p.ProjectTolerance.BudgetPct = details.ToleranceBudgetPct
	}
	if details.ProgramID != nil && details.ProgramRef != nil {
		h.Program = &Ref{ID: *details.ProgramID, Key: *details.ProgramRef, Title: sqlval.Deref(details.ProgramTitle)}
	}
	requests, err := q.ProjectRequests(ctx, h.ID)
	if err != nil {
		return err
	}
	h.Requests = make([]RequestRef, len(requests))
	for i, r := range requests {
		h.Requests[i] = RequestRef{ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State}
	}
	targets, err := q.RequestTargets(ctx, h.ID)
	if err != nil {
		return err
	}
	switch {
	case targets.Regulatory != nil:
		h.RequestTarget, h.RequestTargetKind = DateStr(targets.Regulatory), "regulatory"
	case targets.Desired != nil:
		h.RequestTarget, h.RequestTargetKind = DateStr(targets.Desired), "desired"
	}
	h.Target, h.TargetKind = h.RequestTarget, h.RequestTargetKind
	if h.Deadline != nil {
		h.Target, h.TargetKind = h.Deadline, "project"
	}
	return nil
}

func planItem(r itemssql.ListItemsRow) (Item, error) {
	it := Item{
		ID: r.ID, Key: r.Ref, Title: r.Title, Kind: r.Kind, PhaseID: r.PhaseID, ParentID: r.ParentID,
		State: r.State, StateCategory: r.StateCategory, Start: DateStr(r.StartAt), End: DateStr(r.DueAt),
		Mode: r.DeliveryMode, TeamID: r.TeamID, Team: r.Team, ApplicationID: r.ApplicationID, Application: r.Application,
		SupplierID: r.SupplierID, Supplier: r.Supplier, AssigneeID: r.AssigneeID, Assignee: r.Assignee,
		EffortDays: r.EffortDays, Weight: r.Weight, Contractual: r.Contractual, Declared: r.Declared,
		Capacity: r.Capacity, Epics: []Ref{},
	}
	if r.ImpactID != nil && r.ImpactRef != nil {
		it.Impact = &Ref{ID: *r.ImpactID, Key: *r.ImpactRef, Title: sqlval.Deref(r.ImpactTitle)}
	}
	if r.ActivityPercent != nil {
		it.Declared = r.ActivityPercent
	}
	if err := json.Unmarshal(r.Deps, &it.Deps); err != nil {
		return Item{}, err
	}
	return it, nil
}

// LoadPlan legge fasi e voci del progetto e calcola l'avanzamento di ogni voce.
func (s *Service) LoadPlan(ctx context.Context, tx pgx.Tx, el *engine.Element) (*Plan, error) {
	p := &Plan{}
	h := &p.Project
	h.ID, h.Key, h.Title, h.State, h.StateCategory = el.ID, el.Key, el.Title, el.State, el.StateCategory
	h.Start, h.End = DateStr(el.StartAt), DateStr(el.DueAt)
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	p.Method = st.ProgressMethod
	p.Tolerance = Tolerance{Days: st.ToleranceDays, BudgetPct: st.ToleranceBudgetPct}
	q := itemssql.New(tx)
	if err := loadPlanHead(ctx, q, p); err != nil {
		return nil, err
	}
	phases, err := q.ListPhases(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	p.Phases = make([]Phase, len(phases))
	for i, r := range phases {
		p.Phases[i] = Phase{
			ID: r.ID, Name: r.Name, Ordinal: int(r.Ordinal), GateEnabled: r.GateEnabled, GateStatus: r.GateStatus,
			GateRequestID: r.GateRequestID, GateFromModel: r.GateFromModel, Waiver: r.Waiver, GateContext: r.GateContext,
		}
	}
	if err := GateDetails(ctx, tx, el.ID, p.Phases); err != nil {
		return nil, err
	}
	rows, err := q.ListItems(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	p.Items = make([]Item, len(rows))
	for i, r := range rows {
		if p.Items[i], err = planItem(r); err != nil {
			return nil, err
		}
	}
	if err := loadPlanEpics(ctx, tx, p); err != nil {
		return nil, err
	}
	if err := loadBaseline(ctx, tx, p); err != nil {
		return nil, err
	}
	if err := loadSupplier(ctx, tx, p); err != nil {
		return nil, err
	}
	if err := loadConflicts(ctx, tx, p); err != nil {
		return nil, err
	}
	if err := loadDeps(ctx, tx, p); err != nil {
		return nil, err
	}
	computeItemProgress(p)
	computeItemVariance(p)
	computePhases(p)
	return p, nil
}

func loadPlanEpics(ctx context.Context, tx pgx.Tx, p *Plan) error {
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != TypeWorkPackage || it.Mode == nil || *it.Mode != ModeAgile {
			continue
		}
		ids, err := work.EpicsOfWorkPackage(ctx, tx, it.ID)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			continue
		}
		pr, err := work.ProgressOf(ctx, tx, ids)
		if err != nil {
			return err
		}
		it.EpicProgress = &pr
		rows, err := itemssql.New(tx).VisibleEpics(ctx, ids)
		if err != nil {
			return err
		}
		it.Epics = make([]Ref, len(rows))
		for j, r := range rows {
			it.Epics[j] = Ref{ID: r.ID, Key: r.Ref, Title: r.Title}
		}
	}
	return nil
}

// Tasks traduce le voci per il motore del Gantt.
func (p *Plan) Tasks() []planning.Task {
	out := make([]planning.Task, 0, len(p.Items))
	for _, it := range p.Items {
		deps := it.Deps
		if deps == nil {
			deps = []planning.Dep{}
		}
		out = append(out, planning.Task{ID: it.ID, Key: it.Key, StateCategory: it.StateCategory, Start: it.Start, End: it.End,
			EffortDays: it.EffortDays, Capacity: it.Capacity, Deps: deps, Milestone: it.Kind == TypeMilestone, TeamID: it.TeamID, Team: it.Team})
	}
	return out
}

func Round1(v float64) float64 { return math.Round(v*10) / 10 }
