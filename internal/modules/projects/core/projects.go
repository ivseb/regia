package core

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/rbac"
)

const (
	// SpaceKey è la chiave dello spazio «PRJ», in cui vive ogni progetto.
	SpaceKey = "PRJ"

	// TypeProgram è il tipo di elemento «programma di progetti».
	TypeProgram = "program"
	// TypeProject è il tipo di elemento «progetto».
	TypeProject = "project"
	// TypeWorkPackage è il tipo di elemento «work package».
	TypeWorkPackage = "work_package"
	// TypeActivity è il tipo di elemento «attività del piano».
	TypeActivity = "plan_activity"
	// TypeMilestone è il tipo di elemento «milestone», a durata zero.
	TypeMilestone = "milestone"
	// TypeDeliverable è il tipo di elemento «deliverable» di un work package.
	TypeDeliverable = "deliverable"
	// TypeChangeRequest è il tipo di elemento «change request» sul piano.
	TypeChangeRequest = "change_request"
	// TypeProgressClaim: SAL, stato di avanzamento lavori di un work package del fornitore.
	TypeProgressClaim = "progress_claim"

	// RequestType è il tipo della richiesta d'origine del progetto.
	RequestType = "business_request" // modulo demand
	// ImpactType è il tipo degli impatti di una richiesta, tracciati verso i work package.
	ImpactType = "impact" // modulo architettura

	// RelDependsOn è la relazione di dipendenza tra voci del piano.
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
	ModeAgile = "agile"
	// ModeWaterfall: il work package è consegnato a cascata, con le date nel piano.
	ModeWaterfall = "waterfall"
	// ModeSupplier: il work package è affidato a un fornitore, che dichiara i SAL e consegna i deliverable.
	ModeSupplier = "supplier"
)

// Modes sono i modi di consegna ammessi.
var Modes = []string{ModeAgile, ModeWaterfall, ModeSupplier}

// Templates sono i modelli di progetto.
var Templates = []string{"agile", "waterfall", "mixed", "contract"}

// BudgetFunc restituisce il budget di ogni progetto: i budget del progetto e delle richieste
// confluite, con consuntivo e impegnato di tutta la discendenza. requests dà, per ogni progetto, le sue richieste. Non
// controlla chi guarda (lo fa BudgetVisible); un progetto senza niente da mostrare manca. La imposta il server con il
// modulo finance.
type BudgetFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, requests map[string][]string) (map[string]*Budget, error)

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

// Service è il modulo dei progetti. Budget, Epic, DocsGate e AfterCreate sono agganci opzionali di altri
// moduli, impostati all'avvio: se nil la funzione corrispondente è semplicemente assente.
type Service struct {
	Eng    *engine.Service
	Ap     *approval.Service
	Budget BudgetFunc
	Epic   EpicFunc
	// DocsGate e AfterCreate: gli agganci del piano documentale (modulo pianodoc); nil = nessun piano.
	DocsGate    DocsGateFunc
	AfterCreate AfterCreateFunc
	// Money porta alla firma i soldi chiesti da una variazione; nil = l'importo resta solo dichiarato.
	Money Money
}

// Money fa firmare insieme una variazione e il budget che chiede: chi firma i soldi approva anche la variazione.
type Money interface {
	// InForce: quanto ha il progetto in tutto, anni dopo compresi; falso senza un budget approvato.
	InForce(ctx context.Context, tx pgx.Tx, projectID string) (cents int64, found bool, err error)
	// Ask manda alla firma la nuova versione del budget, o ci riprova; se non può partire torna il motivo.
	Ask(ctx context.Context, tx pgx.Tx, actor engine.Actor, in MoneyAsk) (*MoneyBlock, error)
	// Withdraw ritira i soldi chiesti dalla variazione; falso se non ne aveva in attesa.
	Withdraw(ctx context.Context, tx pgx.Tx, actor engine.Actor, changeID, reason string) (bool, error)
}

// MoneyAsk è la differenza che la variazione chiede sul budget in vigore.
type MoneyAsk struct {
	ChangeID, ProjectID, Reason string
	DeltaCents                  int64
}

// MoneyBlock è il motivo per cui la nuova versione del budget non è partita.
type MoneyBlock struct {
	Code string
	// Parametri diversi per ogni errore; detail è il testo di riserva.
	Params map[string]string
	// Err: l'errore da cui nasce, per chi invia a mano.
	Err error
}

// ---------------------------------------------------------------------------
// Permessi

// PermPlan: pianificare tutti i progetti e decidere su SAL e deliverable (rbac.ProjectsPlan).
const PermPlan = "projects.plan"

// CanPlan dice chi modifica il piano del progetto. Prima bastava
// element.write, su qualsiasi progetto; ora serve una di queste:
//   - il permesso projects.plan (l'ufficio di PMO; chi ha portfolio.admin lo ha per implicazione);
//   - un ruolo che pianifica sul progetto (capacità «plans»: di partenza PM e PMO);
//   - la delega sul processo del progetto (engine.CanConfigure: process.admin, tenant.admin o il
//     responsabile del processo);
//   - compatibilità: element.write insieme a un ruolo qualsiasi sul progetto. Chi pianificava un
//     progetto in cui ha un ruolo non perde l'accesso; chi non c'entra non lo modifica più.
func CanPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	ids, err := PlannedBy(ctx, tx, actor, []string{projectID})
	return len(ids) > 0, err
}

// PlannedBy restituisce i progetti dell'elenco di cui l'attore modifica il piano, con le regole di CanPlan.
func PlannedBy(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectIDs []string) ([]string, error) {
	if actor.Has(PermPlan) || len(projectIDs) == 0 {
		return projectIDs, nil
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return nil, err
	}
	out, err := engine.HasRoleAmong(ctx, tx, projectIDs, actor.MemberID, roles)
	if err != nil {
		return nil, err
	}
	configured, err := processConfiguredBy(ctx, tx, actor, Without(projectIDs, out))
	if err != nil {
		return nil, err
	}
	out = append(out, configured...)
	left := Without(projectIDs, out)
	if len(left) == 0 {
		return out, nil
	}
	if rules, err := rbac.Governance(ctx, tx); err != nil || rules.Mandates {
		return out, err
	}
	if !actor.Has("element.write") || !engine.IsUUID(actor.MemberID) {
		return out, nil
	}
	held, err := changesql.New(tx).HoldsRoleAmong(ctx, changesql.HoldsRoleAmongParams{Ids: left, MemberID: actor.MemberID})
	return append(out, held...), err
}

// Without restituisce gli id dell'elenco che non stanno in drop.
func Without(ids, drop []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(drop, id) {
			out = append(out, id)
		}
	}
	return out
}

// CanDecide dice chi accetta, respinge o annulla l'accettazione di SAL e deliverable: il PM e il PMO
// del progetto e chi ha projects.plan. La decisione conta per i pagamenti: non basta poter
// modificare il piano, e resta separata da chi dichiara (il contatto del fornitore).
func CanDecide(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	if actor.Has(PermPlan) {
		return true, nil
	}
	return engine.HasRoleWith(ctx, tx, projectID, actor.MemberID, engine.CapPlans)
}

// CanConfigureProcess: l'attore configura il processo del progetto (delega o permesso d'area).
func CanConfigureProcess(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	ids, err := processConfiguredBy(ctx, tx, actor, []string{projectID})
	return len(ids) > 0, err
}

// processConfiguredBy: i progetti dell'elenco di cui l'attore configura il processo.
func processConfiguredBy(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectIDs []string) ([]string, error) {
	if actor.Has("process.admin") || actor.Has("tenant.admin") || len(projectIDs) == 0 {
		return projectIDs, nil
	}
	rows, err := changesql.New(tx).ProcessKeys(ctx, projectIDs)
	if err != nil {
		return nil, err
	}
	var out []string
	// Molti progetti seguono lo stesso processo: la delega si chiede una volta per processo.
	allowed := map[string]bool{}
	for _, row := range rows {
		ok, asked := allowed[row.Key]
		if !asked {
			if ok, err = engine.CanConfigure(ctx, tx, actor, engine.AreaProcesses, engine.KindProcess, row.Key); err != nil {
				return nil, err
			}
			allowed[row.Key] = ok
		}
		if ok {
			out = append(out, row.ID)
		}
	}
	return out, nil
}

// CanUpdateItem: oltre a chi pianifica, il responsabile della voce (assegnatario, referente
// del team) aggiorna avanzamento e date previste del suo perimetro.
func CanUpdateItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, el *engine.Element) (bool, error) {
	if ok, err := CanPlan(ctx, tx, actor, projectID); err != nil || ok {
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

// SysActor agisce per conto del motore (regole, migrazione): chi ha fatto avanzare la
// richiesta non deve per forza poter scrivere i progetti.
func SysActor(a engine.Actor) engine.Actor {
	sys := a
	sys.Permissions = append(slices.Clone(a.Permissions), "element.read", "element.write")
	return sys
}

// Project carica un elemento per riferimento e ammette solo i progetti.
func (s *Service) Project(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeProject {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// Installed dice se il tenant ha il modulo dei progetti (tipo project presente).
func Installed(ctx context.Context, tx pgx.Tx) (bool, error) {
	return changesql.New(tx).Installed(ctx, TypeProject)
}
