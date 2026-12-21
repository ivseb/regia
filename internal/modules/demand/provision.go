package demand

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/db"
)

const (
	SpaceKey = "DEM"
	TypeKey  = "business_request"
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

func i64(v int64) *int64 { return &v }

// Soglie di default decise il 2026-11-24 (demand.md §16): fino a 50k lo sponsor,
// fino a 250k anche il PMO, oltre anche il comitato investimenti. Importi in centesimi.
func defaultPolicy() map[string]any {
	sponsor := map[string]any{"approvers": []map[string]string{{"role": "sponsor"}}}
	pmo := map[string]any{"approvers": []map[string]string{{"role": "pmo"}}}
	committee := map[string]any{"approvers": []map[string]string{{"body": "investment_committee"}}}
	return map[string]any{
		"outcomes": map[string]string{"approve": "Pianificazione", "reject": "Respinta", "defer": "Prioritizzazione"},
		"rules": []map[string]any{
			{"when": map[string]any{"amount_lte": i64(5_000_000)}, "steps": []any{sponsor}},
			{"when": map[string]any{"amount_lte": i64(25_000_000)}, "steps": []any{sponsor, pmo}},
			{"when": map[string]any{}, "steps": []any{sponsor, pmo, committee}},
		},
	}
}

// urgencyHelp è il criterio per scegliere l'urgenza (si vede nel modulo del portale).
const urgencyHelp = "Alta: serve entro il trimestre o c'è una scadenza esterna. Media: serve entro l'anno. Bassa: può aspettare."

// benefitsHelp è l'aiuto del campo "Benefici attesi" (si vede nel form e nel dettaglio).
const benefitsHelp = "Risparmi, ricavi, riduzione del rischio: meglio se misurabili."

// Aiuti dei campi che dicono «cosa si chiede» (testo impaginato in Markdown, nel form e nella scheda).
const (
	goalsHelp        = "Che cosa deve cambiare e per chi: uno o più obiettivi, meglio se verificabili."
	requirementsHelp = "Che cosa deve saper fare la soluzione, dal punto di vista del business: un requisito per riga."
	scopeHelp        = "Che cosa è dentro e che cosa è fuori, vincoli, scadenze e dipendenze note."
)

// Provision configura il modulo in un tenant. È idempotente: se il tipo esiste già non fa nulla.
// adminMemberID entra nei gruppi Demand management e PMO e nel comitato, così il tenant
// è utilizzabile subito; l'amministratore li ridistribuisce poi alle persone giuste.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, starterProcess)
}

// ProvisionNew è Provision per le organizzazioni create da ora: il processo di partenza chiede, per inviare
// la richiesta, la descrizione del bisogno e l'unità richiedente (due controlli sul passaggio «Invia»).
// Le organizzazioni esistenti restano come sono: il loro processo non cambia in silenzio.
func ProvisionNew(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	b, err := newStarter()
	if err != nil {
		return err
	}
	return provision(ctx, tx, adminMemberID, b)
}

// newStarter è il pacchetto di partenza con i due controlli sull'invio.
func newStarter() ([]byte, error) {
	var b map[string]any
	if err := json.Unmarshal(starterProcess, &b); err != nil {
		return nil, err
	}
	def, _ := b["definition"].(map[string]any)
	if def == nil {
		return nil, fmt.Errorf("pacchetto di partenza del demand: manca la definizione")
	}
	gates, _ := def["gates"].([]any)
	def["gates"] = append(gates,
		map[string]any{"key": "descrizione", "name": "Descrizione del bisogno", "condition": "description: presente",
			"message": "serve la descrizione del bisogno prima dell'invio"},
		map[string]any{"key": "unita_richiedente", "name": "Unità richiedente", "condition": "unit: presente",
			"message": "serve l'unità richiedente prima dell'invio"})
	trs, _ := def["transitions"].([]any)
	for _, x := range trs {
		if t, _ := x.(map[string]any); t != nil && t["label"] == "Invia" {
			t["gates"] = []any{"descrizione", "unita_richiedente"}
		}
	}
	return json.Marshal(b)
}

func provision(ctx context.Context, tx pgx.Tx, adminMemberID string, starter []byte) error {
	q := requestsql.New(tx)
	exists, err := q.HasType(ctx, TypeKey)
	if err != nil {
		return err
	}
	if exists {
		return ensureProcess(ctx, tx, adminMemberID, starter)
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
	return ensureProcess(ctx, tx, adminMemberID, starter)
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
	fields := []struct {
		key, name, dataType string
		optionSet           *string
		help                string
		markdown            bool
	}{
		{"urgenza", "Urgenza", "enum", &urgency, urgencyHelp, false},
		{"obiettivi", "Obiettivi", "text", nil, goalsHelp, true},
		{"requisiti_business", "Requisiti di business", "text", nil, requirementsHelp, true},
		{"benefici_attesi", "Benefici attesi", "text", nil, benefitsHelp, true},
		{"perimetro_vincoli", "Perimetro e vincoli", "text", nil, scopeHelp, true},
	}
	for i, f := range fields {
		fid := db.NewID()
		settings := "{}"
		if f.markdown {
			settings = `{"markdown": true}`
		}
		if err := q.CreateField(ctx, requestsql.CreateFieldParams{
			ID: fid, Key: f.key, Name: f.name, DataType: f.dataType,
			OptionSetID: f.optionSet, Help: f.help, Settings: []byte(settings),
		}); err != nil {
			return err
		}
		if err := q.AttachField(ctx, requestsql.AttachFieldParams{ID: db.NewID(), TypeID: typeID, FieldID: fid, Ordinal: int32(i)}); err != nil {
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
	for _, g := range []string{"Demand management", "PMO", "Compliance"} {
		gid := db.NewID()
		if err := q.CreateGroup(ctx, requestsql.CreateGroupParams{ID: gid, Name: g}); err != nil {
			return err
		}
		if g == "Compliance" {
			continue // il gruppo nasce vuoto: lo popola l'amministratore
		}
		if err := q.AddGroupMember(ctx, requestsql.AddGroupMemberParams{GroupID: gid, MemberID: adminMemberID}); err != nil {
			return err
		}
	}
	bodyID := db.NewID()
	if err := q.CreateCommittee(ctx, requestsql.CreateCommitteeParams{ID: bodyID, ChairID: &adminMemberID}); err != nil {
		return err
	}
	if err := q.AddCommitteeMember(ctx, requestsql.AddCommitteeMemberParams{BodyID: bodyID, MemberID: adminMemberID}); err != nil {
		return err
	}
	pol, _ := json.Marshal(defaultPolicy())
	return q.CreatePolicy(ctx, requestsql.CreatePolicyParams{ID: db.NewID(), TypeID: &typeID, Stage: ApprovalStage, Rules: pol})
}

// ensureProcess importa e pubblica il pacchetto di partenza se il tipo non ha ancora
// processi. Per i tenant creati prima del motore di processo (workflow nel codice)
// porta anche le richieste esistenti sulla versione 1 e stacca il vecchio workflow.
func ensureProcess(ctx context.Context, tx pgx.Tx, adminMemberID string, starter []byte) error {
	q := requestsql.New(tx)
	t, err := q.TypeProcess(ctx, TypeKey)
	if err != nil {
		return err
	}
	if t.HasProcess {
		return nil
	}
	if err := q.EnsureCompliance(ctx, db.NewID()); err != nil {
		return err
	}
	b, err := engine.ParseBundle(starter)
	if err != nil {
		return err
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
