package core

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/modules/work"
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
	// CarriesScope: il progetto porta budget e interventi della richiesta; un progetto aggiuntivo ha i suoi.
	CarriesScope bool `json:"carries_scope"`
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
	// GateOpenedAlone: approvato senza firma, perché non mancava più niente (GateDecidedAt dice quando).
	GateOpenedAlone bool `json:"gate_opened_alone,omitempty"`
	// AutoGate: il cancello non chiede firme ed è ancora chiuso; dice che cosa aspetta.
	AutoGate *AutoGate `json:"auto_gate,omitempty"`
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

// AutoGate è un cancello che non chiede firme e si apre da solo quando non manca più niente.
type AutoGate struct {
	// Waits: previous (il cancello di una fase prima), documents (Missing), work (il lavoro della fase, quando non ci
	// sono documenti richiesti), check (fase senza documenti né lavoro: la fa passare chi pianifica), nothing (pronto).
	Waits   string       `json:"waits"`
	Missing []MissingDoc `json:"missing,omitempty"`
}

// Item è una voce del piano: work package, attività o milestone.
type Item struct {
	ID            string  `json:"id"`
	Key           string  `json:"key"`
	Title         string  `json:"title"`
	Kind          string  `json:"kind"` // work_package | plan_activity | milestone
	PhaseID       *string `json:"phase_id"`
	ParentID      *string `json:"parent_id"` // work package dell'attività (o della milestone)
	State         string  `json:"state"`
	StateCategory string  `json:"state_category"`
	// Offer: a che punto è la proposta di un work package a chi lo realizza («to_propose», «proposed»);
	// vuoto da quando è accettato in poi.
	Offer         string         `json:"offer,omitempty"`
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
	// RemovalAsked: la variazione che chiede di togliere la voce; finché non è decisa la voce resta nel piano.
	RemovalAsked string `json:"removal_asked,omitempty"`
	// Fornitore: il contatto del fornitore dichiara i SAL (supplier_updates); SAL da
	// accettare, deliverable non annullati e accettati.
	SupplierUpdates      bool `json:"supplier_updates"`
	ClaimsPending        int  `json:"claims_pending"`
	Deliverables         int  `json:"deliverables"`
	DeliverablesAccepted int  `json:"deliverables_accepted"`
	// Conflicts: altri progetti che toccano la stessa applicazione nello stesso periodo.
	Conflicts []Conflict `json:"conflicts,omitempty"`
	// Restricted: l'attore non può leggere la voce; restano date, avanzamento e dipendenze.
	Restricted bool     `json:"restricted,omitempty"`
	Declared   *float64 `json:"-"` // ultima percentuale dichiarata (work package senza epic)
	// EpicIDs: gli epic del work package, anche quelli che chi guarda non legge (contano nei numeri).
	EpicIDs       []string       `json:"-"`
	EpicProgress  *work.Progress `json:"-"` // avanzamento degli epic (work package agile)
	ClaimProgress *float64       `json:"-"` // avanzamento dai SAL accettati (work package del fornitore)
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

// ItemProject restituisce il progetto della voce e il tipo di voce.
func ItemProject(ctx context.Context, tx pgx.Tx, itemID string) (string, string, error) {
	item, err := itemssql.New(tx).ItemProject(ctx, &itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", engine.ErrNotFound
	}
	return item.ProjectID, item.Kind, err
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

// BudgetRequestIDs sono le richieste di cui il progetto porta il budget.
func (h *Head) BudgetRequestIDs() []string {
	ids := make([]string, 0, len(h.Requests))
	for _, r := range h.Requests {
		if r.CarriesScope {
			ids = append(ids, r.ID)
		}
	}
	return ids
}
