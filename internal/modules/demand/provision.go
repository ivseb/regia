package demand

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

const (
	// SpaceKey è la chiave dello spazio delle richieste di business.
	SpaceKey = "DEM"
	// TypeKey è la chiave del tipo di elemento «richiesta di business».
	TypeKey = "business_request"
	// ApprovalStage è la fase in cui si apre l'approvazione dello stage-gate.
	ApprovalStage = "Approvazione"
)

// Il processo (fasi, passaggi, gate, regole) non è nel codice: è il pacchetto di
// partenza starter/demand_standard.json, importato e pubblicato alla creazione del
// tenant e poi modificabile dalla configurazione dei processi.
//
//go:embed starter/demand_standard.json
var starterProcess []byte

// Ruoli sugli oggetti (demand.md §2).
var roles = []struct{ key, name string }{
	{"requester", "Richiedente"},
	{"business_owner", "Referente di business"},
	// Il referente IT è un ruolo come il referente di business, non un campo.
	{"it_contact", "Referente IT"},
	{"sponsor", "Sponsor"},
	{"demand_manager", "Demand manager"},
	{"pmo", "PMO"},
	{"project_manager", "Project manager"},
	{"architect", "Architetto"},
	{"finance", "Finanza"},
	{"compliance", "Compliance"},
}

// Le soglie sono in centesimi. Vince la prima regola applicabile, quindi la
// regola senza soglia deve rimanere per ultima.
func defaultPolicy() approval.Policy {
	sponsor := approval.Step{Approvers: []approval.Approver{{Role: "sponsor"}}}
	pmo := approval.Step{Approvers: []approval.Approver{{Role: "pmo"}}}
	committee := approval.Step{Approvers: []approval.Approver{{Body: "investment_committee"}}}
	var policy approval.Policy
	policy.Outcomes.Approve = "Pianificazione"
	policy.Outcomes.Reject = "Respinta"
	policy.Outcomes.Defer = "Prioritizzazione"
	policy.Rules = []approval.Rule{
		{When: approval.When{AmountLTE: new(int64(5_000_000))}, Steps: []approval.Step{sponsor}},
		{When: approval.When{AmountLTE: new(int64(25_000_000))}, Steps: []approval.Step{sponsor, pmo}},
		{Steps: []approval.Step{sponsor, pmo, committee}},
	}
	return policy
}

// sponsor decide a ogni importo finché l'organizzazione non sceglie uffici e comitati.
var sponsor = approval.Approver{Role: "sponsor"}

// urgencyHelp è il criterio per scegliere l'urgenza (si vede nel modulo del portale).
const urgencyHelp = "Alta: serve entro il trimestre o c'è una scadenza esterna. Media: serve entro l'anno. Bassa: può aspettare."

// benefitsHelp è l'aiuto del campo "Benefici attesi" (si vede nel form e nel dettaglio).
const benefitsHelp = "Risparmi, ricavi, riduzione del rischio: meglio se misurabili."

// Aiuti dei campi che dicono «cosa si chiede» (testo impaginato in Markdown, nel form e nella scheda).
const (
	goalsHelp        = "Che cosa deve cambiare e per chi: uno o più obiettivi, meglio se verificabili."
	inactionHelp     = "Che cosa resta com'è, quanto costa aspettare e quali scadenze si perdono."
	requirementsHelp = "Che cosa deve saper fare la soluzione, dal punto di vista del business: un requisito per riga."
	scopeHelp        = "Che cosa è dentro e che cosa è fuori, vincoli, scadenze e dipendenze note."
)

// Provision configura il modulo in un tenant. È idempotente: se il tipo esiste già non fa nulla.
// adminMemberID entra nei gruppi Demand management e PMO e nel comitato, così il tenant
// è utilizzabile subito; l'amministratore li ridistribuisce poi alle persone giuste.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, nil, true)
}

// ProvisionBase è ProvisionNew senza gruppi, comitato e firme oltre a quella dello sponsor: chi lavora da solo o ha
// un'altra struttura non trova uffici che non ha.
func ProvisionBase(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, func(w *engine.Workflow) {
		requireSubmissionDetails(w)
		engine.WithoutGroupActions(w)
	}, false)
}

// ProvisionStructure aggiunge a un'organizzazione già pronta i gruppi del demand, il comitato investimenti, le regole
// che affidano le richieste ai gruppi e le soglie di firma, se la politica è ancora quella con il solo sponsor. Gruppi e
// comitato nascono vuoti: chi amministra configura, non è una delle figure dell'organizzazione.
func ProvisionStructure(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	q := requestsql.New(tx)
	if err := createGroups(ctx, q, ""); err != nil {
		return err
	}
	b, err := engine.ParseBundle(starterProcess)
	if err != nil {
		return err
	}
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	if err := engine.New().AddGroupActions(ctx, tx, actor, b, "Gruppi che seguono le richieste"); err != nil {
		return err
	}
	full, err := json.Marshal(defaultPolicy())
	if err != nil {
		return err
	}
	changed, err := approval.ApplyStarterPolicy(ctx, tx, ApprovalStage, full, sponsor)
	if err != nil || !changed {
		return err
	}
	return createCommittee(ctx, q, "")
}

// ProvisionNew è Provision per le organizzazioni create da ora: il processo di partenza chiede, per inviare
// la richiesta, la descrizione del bisogno e l'unità richiedente (due controlli sul passaggio «Invia»).
// Le organizzazioni esistenti restano come sono: il loro processo non cambia in silenzio.
func ProvisionNew(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, requireSubmissionDetails, true)
}

func requireSubmissionDetails(w *engine.Workflow) {
	description := engine.Gate{Key: "descrizione", Name: "Descrizione del bisogno", Condition: "description: presente",
		Message: "serve la descrizione del bisogno prima dell'invio"}
	unit := engine.Gate{Key: "unita_richiedente", Name: "Unità richiedente", Condition: "unit: presente",
		Message: "serve l'unità richiedente prima dell'invio"}
	w.Gates = append(w.Gates, description, unit)
	for i, transition := range w.Transitions {
		if transition.Label == "Invia" {
			w.Transitions[i].Gates = []string{description.Key, unit.Key}
		}
	}
}

func provision(ctx context.Context, tx pgx.Tx, adminMemberID string, configure func(*engine.Workflow), structure bool) error {
	q := requestsql.New(tx)
	exists, err := q.HasType(ctx, TypeKey)
	if err != nil {
		return err
	}
	if exists {
		return ensureProcess(ctx, tx, adminMemberID, configure, structure)
	}
	stateSet := db.NewID()
	if err := q.CreateStateSet(ctx, stateSet); err != nil {
		return err
	}
	// Le fasi diventano opzioni di questo insieme quando il processo si pubblica.
	typeID := db.NewID()
	if err := q.CreateType(ctx, requestsql.CreateTypeParams{ID: typeID, Key: TypeKey, StateSetID: &stateSet}); err != nil {
		return err
	}

	if err := createExampleFields(ctx, q, typeID); err != nil {
		return err
	}
	if err := createDemandSpace(ctx, q, typeID, adminMemberID); err != nil {
		return err
	}
	rules, err := json.Marshal(defaultPolicy())
	if err != nil {
		return err
	}
	if structure {
		if err := createGroups(ctx, q, adminMemberID); err != nil {
			return err
		}
		if err := createCommittee(ctx, q, adminMemberID); err != nil {
			return err
		}
	} else if rules, err = approval.SimpleStarterPolicy(rules, sponsor); err != nil {
		return err
	}
	if err := q.CreatePolicy(ctx, requestsql.CreatePolicyParams{ID: db.NewID(), TypeID: &typeID, Stage: ApprovalStage, Rules: rules}); err != nil {
		return err
	}
	return ensureProcess(ctx, tx, adminMemberID, configure, structure)
}

func createExampleFields(ctx context.Context, q *requestsql.Queries, typeID string) error {
	// Campi personalizzati di esempio: il tenant ne aggiunge altri dalla configurazione.
	urgency := db.NewID()
	if err := q.CreateUrgencySet(ctx, urgency); err != nil {
		return err
	}
	for i, n := range []string{"Alta", "Media", "Bassa"} {
		if err := q.CreateOption(ctx, requestsql.CreateOptionParams{ID: db.NewID(), OptionSetID: urgency, Name: n, Ordinal: int32(i)}); err != nil {
			return err
		}
	}
	// I testi lunghi sono Markdown: la scheda li impagina nel riquadro «Cosa si chiede», insieme alla descrizione.
	add := func(i int, dataType string, optionSet *string, f AskField) error {
		settings, err := json.Marshal(engine.FieldSettings{Markdown: dataType == "text", FromDiscovery: f.Discovery})
		if err != nil {
			return err
		}
		fid := db.NewID()
		if err := q.CreateField(ctx, requestsql.CreateFieldParams{
			ID: fid, Key: f.Key, Name: f.Name, DataType: dataType, OptionSetID: optionSet, Help: f.Help, Settings: settings,
		}); err != nil {
			return err
		}
		return q.AttachField(ctx, requestsql.AttachFieldParams{ID: db.NewID(), TypeID: typeID, FieldID: fid, Ordinal: int32(i)})
	}
	if err := add(0, "enum", &urgency, AskField{Key: "urgenza", Name: "Urgenza", Help: urgencyHelp}); err != nil {
		return err
	}
	for i, f := range AskFields() {
		if err := add(i+1, "text", nil, f); err != nil {
			return err
		}
	}
	return nil
}

func createDemandSpace(ctx context.Context, q *requestsql.Queries, typeID, adminMemberID string) error {
	spaceID := db.NewID()
	if err := q.CreateSpace(ctx, requestsql.CreateSpaceParams{ID: spaceID, Key: SpaceKey, LeadID: &adminMemberID}); err != nil {
		return err
	}
	if err := q.AttachType(ctx, requestsql.AttachTypeParams{SpaceID: spaceID, TypeID: typeID}); err != nil {
		return err
	}

	for _, r := range roles {
		if err := q.CreateRole(ctx, requestsql.CreateRoleParams{
			ID: db.NewID(), Key: &r.key, Name: r.name, Capabilities: engine.DefaultCapsJSON(r.key),
		}); err != nil {
			return err
		}
		// Le chiavi che sono già ruoli di sistema (richiedente, architetto, finanza) prendono le capacità e l'ambito sugli elementi.
		if err := q.SetRoleScope(ctx, requestsql.SetRoleScopeParams{Key: &r.key, Capabilities: engine.DefaultCapsJSON(r.key)}); err != nil {
			return err
		}
	}
	return nil
}

// createGroups crea i gruppi che mancano; quelli che ci sono già restano con le loro persone.
// adminMemberID entra in Demand management e PMO, se indicato.
func createGroups(ctx context.Context, q *requestsql.Queries, adminMemberID string) error {
	for _, g := range []string{"Demand management", "PMO", "Compliance"} {
		gid := db.NewID()
		created, err := q.CreateGroup(ctx, requestsql.CreateGroupParams{ID: gid, Name: g})
		if err != nil {
			return err
		}
		if created > 0 && g == demandGroupName {
			// Il periodo delle richieste lo gestisce chi segue la domanda. Vale solo alla nascita del gruppo: chi amministra
			// può togliere il ruolo o darlo ad altri.
			if err := q.AssignGroupRole(ctx, requestsql.AssignGroupRoleParams{GroupID: gid, RoleKey: rbac.CampaignManagerRole}); err != nil {
				return err
			}
		}
		if created == 0 || adminMemberID == "" || g == "Compliance" {
			continue
		}
		if err := q.AddGroupMember(ctx, requestsql.AddGroupMemberParams{GroupID: gid, MemberID: adminMemberID}); err != nil {
			return err
		}
	}
	return nil
}

// createCommittee crea il comitato investimenti, retto da adminMemberID se indicato e altrimenti senza nessuno.
func createCommittee(ctx context.Context, q *requestsql.Queries, adminMemberID string) error {
	bodyID := db.NewID()
	if err := q.CreateCommittee(ctx, requestsql.CreateCommitteeParams{ID: bodyID, ChairID: sqlval.OptionalString(adminMemberID)}); err != nil || adminMemberID == "" {
		return err
	}
	return q.AddCommitteeMember(ctx, requestsql.AddCommitteeMemberParams{BodyID: bodyID, MemberID: adminMemberID})
}

// ensureProcess importa e pubblica il pacchetto di partenza se il tipo non ha ancora
// processi. Per i tenant creati prima del motore di processo (workflow nel codice)
// porta anche le richieste esistenti sulla versione 1 e stacca il vecchio workflow.
func ensureProcess(ctx context.Context, tx pgx.Tx, adminMemberID string, configure func(*engine.Workflow), structure bool) error {
	q := requestsql.New(tx)
	t, err := q.TypeProcess(ctx, TypeKey)
	if err != nil {
		return err
	}
	if t.HasProcess {
		return nil
	}
	if structure {
		if err := q.EnsureCompliance(ctx, db.NewID()); err != nil {
			return err
		}
	}
	b, err := engine.ParseBundle(starterProcess)
	if err != nil {
		return err
	}
	if configure != nil {
		configure(b.Definition)
	}
	// Il provisioning avviene come amministratore del tenant. Il pacchetto usa solo
	// condizioni (nessun controllo dei moduli), quindi basta un motore senza registrazioni.
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	p, problems, err := engine.New().Import(ctx, tx, actor, b, true)
	if err != nil {
		return fmt.Errorf("pacchetto di partenza del demand: %w %v", err, problems)
	}
	vid, err := q.PublishedVersion(ctx, p.ID)
	if err != nil {
		return err
	}
	if err := q.AssignVersion(ctx, requestsql.AssignVersionParams{TypeID: t.ID, ProcessVersionID: &vid}); err != nil {
		return err
	}
	return q.DetachWorkflow(ctx, t.ID)
}
