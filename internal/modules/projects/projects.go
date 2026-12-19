// Package projects è il progetto sopra le epiche: la
// richiesta dice perché e quanto, il progetto come, quando e chi, l'epic cosa fa un team.
//
// Il progetto è un elemento di tipo project del motore unico, nello spazio PRJ, con il suo
// piano: fasi (plan_phases, con un cancello di approvazione facoltativo), work package
// (ext_work_package, ognuno con il suo modo di consegna), attività dei work package a cascata
// (ext_plan_activity) e milestone (ext_milestone). Le date stanno in elements.start_at /
// due_at, le dipendenze nelle relazioni depends_on con gli attributi kind (fs, ss, ff) e lag;
// il motore del Gantt è quello del modulo planning.
//
// Nasce da una richiesta approvata (che diventa direttamente il progetto, con gli impatti come
// work package agili) oppure da zero. I numeri del progetto (avanzamento pesato sulle stime,
// date, milestone, ritardi, dipendenze bloccate, budget, scostamenti dalla baseline) li calcola
// una sola funzione: Numbers.
//
// Passo 3: la baseline è una fotografia immutabile del piano (plan_baselines). La prima la fissa
// il PM; quando una modifica porta una milestone o la fine del progetto oltre le tolleranze del
// tenant, nasce una change request (ext_change_request) che passa dal motore delle approvazioni
// e, approvata, diventa la nuova baseline.
//
// Passo 4: il work package del fornitore ha contratto, SAL (ext_progress_claim) e deliverable
// (ext_deliverable), dichiarati dal contatto del fornitore o dal PM e accettati dal PM; due
// progetti sulla stessa applicazione nello stesso periodo sono un conflitto, mostrato nel piano e
// segnalato al team owner; il programma raggruppa progetti con numeri aggregati da computeNumbers.
package projects

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/rbac"
)

const (
	SpaceKey = "PRJ"

	TypeProgram       = "program"
	TypeProject       = "project"
	TypeWorkPackage   = "work_package"
	TypeActivity      = "plan_activity"
	TypeMilestone     = "milestone"
	TypeDeliverable   = "deliverable"
	TypeChangeRequest = "change_request"
	// TypeProgressClaim: SAL, stato di avanzamento lavori di un work package del fornitore.
	TypeProgressClaim = "progress_claim"

	RequestType = "business_request" // modulo demand
	ImpactType  = "impact"           // modulo architettura

	RelDependsOn = "depends_on"

	// RoleSupplierContact: il contatto del fornitore sul work package. Se il work package lo
	// prevede (supplier_updates) dichiara i SAL e consegna i deliverable.
	RoleSupplierContact = "supplier_contact"

	// SubjectPhaseGate: approvazione del cancello di una fase, nel motore delle approvazioni.
	SubjectPhaseGate = "phase_gate"
	// GatePolicyStage: la politica di approvazione dei cancelli (approval_policies.stage).
	GatePolicyStage = "Cancello di fase"
	// SubjectChangeRequest: approvazione di una change request.
	SubjectChangeRequest = "change_request"
	// CRPolicyStage: la politica di approvazione delle change request.
	CRPolicyStage = "Change request"

	// Modi di consegna di un work package.
	ModeAgile     = "agile"
	ModeWaterfall = "waterfall"
	ModeSupplier  = "supplier"
)

// Modes sono i modi di consegna ammessi.
var Modes = []string{ModeAgile, ModeWaterfall, ModeSupplier}

// Templates sono i modelli di progetto.
var Templates = []string{"agile", "waterfall", "mixed", "contract"}

//go:embed starter/*.json
var starters embed.FS

var processFiles = []string{"program_standard.json", "project_standard.json", "work_package_standard.json",
	"plan_activity_standard.json", "milestone_standard.json", "change_request_standard.json",
	"progress_claim_standard.json", "deliverable_standard.json"}

// BudgetFunc restituisce il budget del progetto: i budget del progetto e delle richieste
// confluite, con consuntivo e impegnato di tutta la discendenza. Non controlla chi guarda (lo fa
// budgetVisible); restituisce nil se non c'è niente da mostrare. La imposta il server con il modulo
// finance.
type BudgetFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, requestIDs []string) (*Budget, error)

// EpicFunc crea (se manca) l'epic di un work package agile: la imposta il server con il
// modulo del lavoro (create_epic degli impatti).
type EpicFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpRef string) (*engine.Element, error)

// MissingDoc è un documento richiesto dal piano documentale e non ancora approvato.
type MissingDoc struct {
	Name   string `json:"name"`
	Author string `json:"author"`
	// PageKey: la pagina del documento, per il collegamento accanto al pulsante del cancello.
	PageKey string `json:"page_key,omitempty"`
}

// DocsGateFunc elenca i documenti richiesti entro la fase (e le precedenti) e non approvati; block dice se il
// cancello di fase si blocca (modalità «blocco») o solo avvisa. La imposta il server con il modulo pianodoc.
type DocsGateFunc func(ctx context.Context, tx pgx.Tx, projectID, phaseID string) (missing []MissingDoc, block bool, err error)

// AfterCreateFunc reagisce alla nascita di un progetto (dopo la scelta del processo): il piano documentale vi crea i
// documenti richiesti dai dati del progetto.
type AfterCreateFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element) error

type Service struct {
	eng    *engine.Service
	ap     *approval.Service
	Budget BudgetFunc
	Epic   EpicFunc
	// DocsGate e AfterCreate: gli agganci del piano documentale (modulo pianodoc); nil = nessun piano.
	DocsGate    DocsGateFunc
	AfterCreate AfterCreateFunc
}

// New crea il servizio senza registrarlo sul motore (per il provisioning).
func New(eng *engine.Service) *Service { return &Service{eng: eng} }

// Register collega il modulo al motore: fatti, pacchetti di partenza, reazione ai passaggi
// (la richiesta approvata diventa il progetto; cancelli delle fasi) ed esito dei cancelli.
func Register(eng *engine.Service, ap *approval.Service) *Service {
	s := &Service{eng: eng, ap: ap}
	eng.Facts(TypeWorkPackage, s.wpFacts)
	eng.Facts(TypeProject, s.projectFacts)
	describe(eng)
	eng.OnTransition(s.afterTransition)
	// Condizioni dell'approvazione ancora aperte all'avvio dell'esecuzione (start_conditions.go).
	eng.OnTransitionWarning(s.conditionsWarning)
	// Cancello di una fase precedente ancora da approvare: il passaggio è bloccato prima del clic (start_gate.go).
	eng.OnTransitionWarning(s.gateBlocks)
	for _, f := range processFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			panic(err)
		}
		eng.Starter(raw)
	}
	if ap != nil {
		ap.OnClose(SubjectPhaseGate, s.gateClosed)
		// I firmatari esclusi all'invio restano tali. Le nuove assegnazioni
		// e ore vengono verificate di nuovo alla firma, anche per i delegati.
		approval.RegisterContributors(SubjectPhaseGate, `select unnest(st.review_exclusions)
            union select phase_contributors(p.id) from plan_phases p
            where st.review_exclusions is not null and p.tenant_id=rq.tenant_id and p.gate_request_id=rq.id`)
		ap.OnClose(SubjectChangeRequest, s.changeRequestClosed)
	}
	return s
}

func describe(eng *engine.Service) {
	eng.DescribeFacts(TypeWorkPackage,
		engine.FactInfo{Key: "delivery_mode", Name: "Modo di consegna", Kind: "text", Values: Modes, Example: ModeAgile,
			ValueNames: map[string]string{ModeAgile: "agile", ModeWaterfall: "a cascata", ModeSupplier: "affidato a un fornitore"}},
		engine.FactInfo{Key: "owner", Name: "Responsabile del work package (team, persona o fornitore)", Kind: "presence"},
		engine.FactInfo{Key: "team", Name: "Team responsabile", Kind: "text"},
		engine.FactInfo{Key: "project", Name: "Progetto", Kind: "text"},
		engine.FactInfo{Key: "phase", Name: "Fase del piano", Kind: "text"},
		engine.FactInfo{Key: "plan_progress", Name: "Avanzamento nel piano (%)", Kind: "number", Example: "100"},
	)
	// I campi del progetto padre: «progetto.dimensione», «progetto.metodologia»… (parent_facts.go del motore).
	eng.DescribeParentFacts(TypeWorkPackage, TypeProject, "project", "Progetto")
	eng.DescribeFacts(TypeProject,
		engine.FactInfo{Key: "model", Name: "Modello di progetto", Kind: "text", Values: Templates, Example: "mixed",
			ValueNames: map[string]string{"agile": "agile", "waterfall": "a cascata", "mixed": "misto", "contract": "commessa"}},
		engine.FactInfo{Key: "progress", Name: "Avanzamento del progetto (%)", Kind: "number", Example: "100"},
		engine.FactInfo{Key: "work_package", Name: "Work package", Kind: "number"},
		engine.FactInfo{Key: "open_work_packages", Name: "Work package ancora aperti", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "late_milestones", Name: "Milestone in ritardo", Kind: "number", Example: "0"},
	)
}

// ---------------------------------------------------------------------------
// Permessi

// PermPlan: pianificare tutti i progetti e decidere su SAL e deliverable (rbac.ProjectsPlan).
const PermPlan = "projects.plan"

// canPlan dice chi modifica il piano del progetto. Prima bastava
// element.write, su qualsiasi progetto; ora serve una di queste:
//   - il permesso projects.plan (l'ufficio di PMO; chi ha portfolio.admin lo ha per implicazione);
//   - un ruolo che pianifica sul progetto (capacità «plans»: di partenza PM e PMO);
//   - la delega sul processo del progetto (engine.CanConfigure: process.admin, tenant.admin o il
//     responsabile del processo);
//   - compatibilità: element.write insieme a un ruolo qualsiasi sul progetto. Chi pianificava un
//     progetto in cui ha un ruolo non perde l'accesso; chi non c'entra non lo modifica più.
func canPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	if actor.Has(PermPlan) {
		return true, nil
	}
	if ok, err := engine.HasRoleWith(ctx, tx, projectID, actor.MemberID, engine.CapPlans); err != nil || ok {
		return ok, err
	}
	if ok, err := canConfigureProcess(ctx, tx, actor, projectID); err != nil || ok {
		return ok, err
	}
	if rules, err := rbac.Governance(ctx, tx); err != nil || rules.Mandates {
		return false, err
	}
	if !actor.Has("element.write") || !engine.IsUUID(actor.MemberID) {
		return false, nil
	}
	var has bool
	err := tx.QueryRow(ctx, `select exists (select 1 from stakeholders sh where sh.element_id = $1
		and (sh.member_id = $2::uuid or sh.group_id in (select member_groups($2::uuid))))`, projectID, actor.MemberID).Scan(&has)
	return has, err
}

// canDecide dice chi accetta, respinge o annulla l'accettazione di SAL e deliverable: il PM e il PMO
// del progetto e chi ha projects.plan. La decisione conta per i pagamenti: non basta poter
// modificare il piano, e resta separata da chi dichiara (il contatto del fornitore).
func canDecide(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	if actor.Has(PermPlan) {
		return true, nil
	}
	return engine.HasRoleWith(ctx, tx, projectID, actor.MemberID, engine.CapPlans)
}

// canConfigureProcess: l'attore configura il processo del progetto (delega o permesso d'area).
func canConfigureProcess(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	if actor.Has("process.admin") || actor.Has("tenant.admin") {
		return true, nil
	}
	var key *string
	if err := tx.QueryRow(ctx, `select p.key from elements e
		join process_versions v on v.tenant_id = e.tenant_id and v.id = e.process_version_id
		join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
		where e.id = $1`, projectID).Scan(&key); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if key == nil {
		return false, nil
	}
	return engine.CanConfigure(ctx, tx, actor, engine.AreaProcesses, engine.KindProcess, *key)
}

// canUpdateItem: oltre a chi pianifica, il responsabile della voce (assegnatario, referente
// del team) aggiorna avanzamento e date previste del suo perimetro.
func canUpdateItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, el *engine.Element) (bool, error) {
	if ok, err := canPlan(ctx, tx, actor, projectID); err != nil || ok {
		return ok, err
	}
	if el.AssigneeID != nil && *el.AssigneeID == actor.MemberID {
		return true, nil
	}
	// Il contatto del fornitore aggiorna il suo work package come il referente del team.
	owners := []string{"team_lead", RoleSupplierContact, RoleAreaPM}
	// Più i ruoli che l'organizzazione ha dichiarato capaci di pianificare la parte.
	if part, err := engine.RolesWith(ctx, tx, engine.CapPlansPart); err != nil {
		return false, err
	} else {
		owners = append(owners, part...)
	}
	ok, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, owners)
	if err != nil || ok || el.ParentID == nil {
		return ok, err
	}
	// Le attività ereditano il referente del work package.
	return engine.HasRole(ctx, tx, *el.ParentID, actor.MemberID, owners)
}

// sysActor agisce per conto del motore (regole, migrazione): chi ha fatto avanzare la
// richiesta non deve per forza poter scrivere i progetti.
func sysActor(a engine.Actor) engine.Actor {
	sys := a
	sys.Permissions = append(slices.Clone(a.Permissions), "element.read", "element.write")
	return sys
}

func (s *Service) project(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeProject {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// installed dice se il tenant ha il modulo dei progetti (tipo project presente).
func installed(ctx context.Context, tx pgx.Tx) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, "select exists (select 1 from element_types where key = $1 and archived_at is null)", TypeProject).Scan(&ok)
	return ok, err
}

// ---------------------------------------------------------------------------
// Fatti per le condizioni dei processi

func (s *Service) wpFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	var mode, project string
	var team, phase, supplier *string
	var projectType string
	var projectFields []byte
	err := tx.QueryRow(ctx, `select x.delivery_mode, p.title, t.name, ph.name, sp.title, p.type_id::text, p.fields
		from ext_work_package x
		join elements p on (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) and p.tenant_id = x.tenant_id and p.id = x.project_id
		left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
		left join plan_phases ph on ph.tenant_id = x.tenant_id and ph.id = x.phase_id
		left join elements sp on (sp.confidential_root_id is null or conf_viewer_ok(sp.confidential_root_id)) and sp.tenant_id = x.tenant_id and sp.id = x.supplier_id
		where x.element_id = $1`, el.ID).Scan(&mode, &project, &team, &phase, &supplier, &projectType, &projectFields)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// I campi del progetto padre come fatti «progetto.<campo>» (progetto resta il titolo).
	var pf map[string]any
	if len(projectFields) > 0 {
		if err := json.Unmarshal(projectFields, &pf); err != nil {
			return err
		}
	}
	if err := engine.PrefixedFieldFacts(ctx, tx, projectType, pf, "project", f); err != nil {
		return err
	}
	f.Set("delivery_mode", mode)
	f.Set("team", team)
	f.Set("project", project)
	f.Set("phase", phase)
	f.Set("owner", team != nil || el.AssigneeID != nil || supplier != nil)
	p, err := s.loadPlanByItem(ctx, tx, el.ID)
	if err != nil || p == nil {
		return err
	}
	for _, it := range p.Items {
		if it.ID == el.ID {
			f.Set("plan_progress", it.Progress)
		}
	}
	return nil
}

func (s *Service) projectFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	var tpl string
	if err := tx.QueryRow(ctx, "select template from ext_project where element_id = $1", el.ID).Scan(&tpl); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	f.Set("model", tpl)
	p, err := s.loadPlan(ctx, tx, el)
	if err != nil {
		return err
	}
	n := computeNumbers(p, today())
	f.Set("progress", n.Progress)
	f.Set("work_package", n.WorkPackages)
	f.Set("open_work_packages", n.WorkPackages-n.WorkPackagesDone)
	late := 0
	for _, l := range n.Late {
		if l.Kind == TypeMilestone {
			late++
		}
	}
	f.Set("late_milestones", late)
	return nil
}

// ---------------------------------------------------------------------------
// Reazione ai passaggi di fase

func (s *Service) afterTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	switch el.TypeKey {
	case RequestType:
		return s.requestMoved(ctx, tx, ev)
	case TypeProject:
		// Il progetto in esecuzione o chiuso porta con sé la richiesta (consistency.go).
		return s.projectMoved(ctx, tx, ev)
	case TypeProgressClaim, TypeDeliverable:
		// «Ritira» il SAL o «Annulla» il deliverable dal processo.
		if el.StateCategory == "cancelled" {
			return supplierCancelled(ctx, tx, el)
		}
		return nil
	case TypeChangeRequest:
		// «Ritira» dal processo: la change request da inviare non serve più.
		if el.StateCategory == "cancelled" {
			_, err := tx.Exec(ctx, "update ext_change_request set status = 'withdrawn', decided_at = now() where element_id = $1 and status = 'draft'", el.ID)
			return err
		}
		return nil
	case TypeWorkPackage, TypeActivity, TypeMilestone:
		if el.TypeKey == TypeMilestone {
			if _, err := tx.Exec(ctx, `update ext_milestone set actual_date = case when $2 then coalesce(actual_date, current_date) end
				where element_id = $1`, el.ID, el.StateCategory == "done"); err != nil {
				return err
			}
		}
		// Un work package o una milestone annullati escono dal perimetro della baseline.
		if el.StateCategory == "cancelled" && el.TypeKey != TypeActivity {
			if projectID, _, err := itemProject(ctx, tx, el.ID); err == nil {
				return s.checkTolerances(ctx, tx, sysActor(ev.Actor), projectID)
			} else if !errors.Is(err, engine.ErrNotFound) {
				return err
			}
			return nil
		}
		// Scavalcato d'ufficio da chi amministra (engine/by_admin.go): il cancello era tra i controlli.
		if ev.System || ev.Overridden || (el.StateCategory != "in_progress" && el.StateCategory != "done") {
			return nil
		}
		// Accettare la parte non è avviare il lavoro (start_gate.go).
		if m, _, err := s.eng.MeaningOfElement(ctx, tx, el.ID); err == nil && m == engine.MeaningAccepted {
			return nil
		}
		return checkGate(ctx, tx, el)
	}
	return nil
}

// requestMoved: la richiesta approvata diventa direttamente il progetto (se il tenant non
// l'ha spento nelle impostazioni dei progetti).
func (s *Service) requestMoved(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ok, err := installed(ctx, tx); err != nil || !ok {
		return err
	}
	st, err := GetSettings(ctx, tx)
	if err != nil || !st.AutoFromRequest {
		return err
	}
	var has bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from project_requests where request_id = $1)", ev.Element.ID).Scan(&has); err != nil || has {
		return err
	}
	ok, err := requestApproved(ctx, tx, ev.Element)
	if err != nil || !ok {
		return err
	}
	_, _, err = s.fromRequest(ctx, tx, sysActor(ev.Actor), ev.Element, "")
	return err
}

// checkGate: una voce di una fase non parte finché un cancello acceso di una fase precedente
// non è approvato (cancello facoltativo, per fase). Per le persone il passaggio è
// già bloccato prima (gateBlocks, start_gate.go); qui restano le regole dei processi.
func checkGate(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	g, err := closedGateOf(ctx, tx, el.ID)
	if err != nil || g == nil {
		return err
	}
	return engine.InvalidParams("validation.projects.gate_closed", "state", map[string]any{"phase": g.Phase},
		"la fase «%s» ha un cancello da approvare prima di andare avanti", g.Phase)
}
