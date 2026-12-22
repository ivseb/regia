package approval

// «Chi approva» (configurazione delegata; docs/development/who-approves.md): le
// politiche di approvazione come le vede chi le amministra. Elenco con il «dove» (processo e
// fase, oppure l'area: budget, trasferimenti, rischi…), lettura con i nomi leggibili degli
// approvatori, anteprima di «cosa cambia», salvataggio con versione e storico. La validazione
// sta in policies_check.go.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Aree delle politiche: dicono a cosa serve l'iter e come si legge.
const (
	AreaProcess       = "process"         // fase di un processo (stage-gate delle richieste e simili)
	AreaKBDocument    = "kb_document"     // documenti controllati della knowledge (processo del tipo page)
	AreaBudget        = "budget"          // @budget
	AreaTransfer      = "budget_transfer" // @budget_transfer
	AreaRisk          = "risk_acceptance" // @risk_acceptance
	AreaException     = "exception"       // @exception, deroghe ai requisiti
	AreaVuln          = "vuln_exception"  // @vuln_exception
	AreaGateOverride  = "gate_override"   // @gate_override, deroghe ai gate di rilascio
	AreaProjectGate   = "project_gate"    // «Cancello di fase» dei progetti
	AreaChangeRequest = "change_request"  // «Change request» dei progetti
	AreaTestAccept    = "test_acceptance" // @test_acceptance, accettazione del business sui cicli di test
	AreaOther         = "other"
)

// Tipi di soglia ammessi da un'area.
const (
	ThresholdAmount = "amount" // amount_lte / amount_gt, in centesimi
	ThresholdRisk   = "risk"   // risk_lte / risk_gt, punteggio
	ThresholdNone   = "none"   // una sola regola, senza soglie
	ThresholdAny    = "any"    // politica che il motore non conosce: nessun controllo sul tipo
)

// Chiavi scritte qui e non importate dai moduli, come in admin.go.
var stageAreas = map[string]string{
	"@budget": AreaBudget, "@budget_transfer": AreaTransfer, "@risk_acceptance": AreaRisk,
	"@exception": AreaException, "@vuln_exception": AreaVuln, "@gate_override": AreaGateOverride,
	"@test_acceptance": AreaTestAccept,
}

// Nomi delle politiche create dalla prima modifica (le altre nascono con il modulo).
var creatableStages = map[string]string{
	"@risk_acceptance": "Accettazione del rischio",
	"@exception":       "Approvazione delle deroghe",
	"@vuln_exception":  "Approvazione delle eccezioni sulle vulnerabilità",
	"@gate_override":   "Approvazione degli override del gate",
	"@test_acceptance": "Accettazione del business sui test",
}

const projectTypeKey, pageTypeKey = "project", "page"

// commonFactTypes: per le politiche senza tipo unico, i tipi degli elementi su cui si decide.
var commonFactTypes = map[string][]string{
	AreaBudget:   {"business_request", "project"},
	AreaTransfer: {"business_request", "project"},
}

var projectStages = map[string]string{"Cancello di fase": AreaProjectGate, "Change request": AreaChangeRequest}

// ErrPolicyChanged: la politica è stata salvata da qualcun altro dopo che la si è letta.
var ErrPolicyChanged = fmt.Errorf("%w: la politica è stata modificata nel frattempo, ricarica e riprova", engine.ErrConflict)

// PolicyProcess è un processo in cui la politica decide l'uscita da una fase.
type PolicyProcess struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Phase string `json:"phase"`
}

// Manager è chi amministra l'iter: un ruolo che concede il permesso d'area o un gruppo che lo ha.
type Manager struct {
	Kind string `json:"kind"` // role | group | person
	Name string `json:"name"`
	// Owner: è un responsabile vero (incarico di gestore); gli altri vengono dai ruoli che hanno il permesso.
	Owner bool `json:"owner"`
	// People: quante persone ha il gruppo responsabile.
	People int `json:"people,omitempty"`
}

// PolicySummary è una politica nell'elenco di «Chi approva».
type PolicySummary struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Stage     string          `json:"stage"`
	Type      string          `json:"type"` // chiave del tipo; vuota = tutti i tipi
	Area      string          `json:"area"`
	Processes []PolicyProcess `json:"processes"`
	// Thresholds: amount | risk | none | any. NeedsSteps: ogni soglia vuole almeno un passo
	// (tutte tranne budget e trasferimenti, dove una soglia senza passi vuol dire «nessuna approvazione»).
	Thresholds string `json:"thresholds"`
	// FactType: chiave del tipo i cui fatti si usano nella condizione libera delle regole (When.If); vuota se la
	// politica non vale per un tipo solo e quindi non si può scrivere una condizione a parole.
	FactType string `json:"fact_type"`
	// FactTypes: i tipi coinvolti quando la politica non vale per un tipo solo; la condizione libera si scrive con i
	// dati comuni a tutti (engine.CommonFacts). Vuoto se FactType c'è o la condizione non si scrive.
	FactTypes   []string   `json:"fact_types"`
	NeedsSteps  bool       `json:"needs_steps"`
	HasOutcomes bool       `json:"has_outcomes"`
	Version     int        `json:"version"`
	UpdatedAt   *time.Time `json:"updated_at"`
	UpdatedBy   *string    `json:"updated_by"` // nome di chi ha scritto la versione in vigore
	CanEdit     bool       `json:"can_edit"`
	// Perm: permesso d'area che serve (oltre a tenant.admin); vuoto = solo tenant.admin.
	Perm      string    `json:"perm"`
	ManagedBy []Manager `json:"managed_by"`
	// OpenRequests: approvazioni in attesa aperte con questa politica.
	OpenRequests int `json:"open_requests"`

	typeID string
}

// PolicyDetail è una politica con le regole e i nomi leggibili degli approvatori.
type PolicyDetail struct {
	PolicySummary
	Rules Policy `json:"rules"`
	// Names: "role:<chiave>", "body:<id o tipo>", "member:<id>" → nome da mostrare.
	Names map[string]string `json:"names"`
	// Ambiguous: "body:<tipo>" → gli organi di quel tipo, quando sono più d'uno (bodies.go): la
	// vista chiede di scegliere quello preciso.
	Ambiguous map[string][]Choice `json:"ambiguous"`
	// Phases: fasi dei processi del tipo, per gli esiti.
	Phases []string `json:"phases"`
}

// PolicyFilter restringe l'elenco: a un processo (le fasi con approvazione del suo tipo), a
// uno stage (es. "@budget") o a un'area.
type PolicyFilter struct {
	Process string
	Stage   string
	Area    string
}

type procInfo struct {
	key, name, typeID string
	phases            []string
}

func canRead(a engine.Actor) bool { return a.Has("element.read") || a.Has(permTenantAdmin) }

// loadProcesses: processi non archiviati con le fasi della versione in vigore.
func loadProcesses(ctx context.Context, tx pgx.Tx) ([]procInfo, error) {
	rows, err := policysql.New(tx).PublishedProcesses(ctx)
	if err != nil {
		return nil, err
	}
	var out []procInfo
	for _, p := range rows {
		var def struct {
			Phases []struct {
				Name string `json:"name"`
			} `json:"phases"`
		}
		_ = json.Unmarshal(p.Definition, &def) // definizione illeggibile: il processo si mostra senza fasi
		x := procInfo{key: p.Key, name: p.Name, typeID: p.TypeID}
		for _, ph := range def.Phases {
			x.phases = append(x.phases, ph.Name)
		}
		out = append(out, x)
	}
	return out, nil
}

func hasPhase(phases []string, name string) (string, bool) {
	for _, ph := range phases {
		if strings.EqualFold(ph, name) {
			return ph, true
		}
	}
	return "", false
}

// AreaOf dice a che area di «Chi approva» appartiene una politica, dalla fase e dalla chiave del tipo (vuota = tutti i tipi).
// Serve anche a chi elenca le regole fuori da «Chi approva», per nominarle come lì.
func AreaOf(stage, typeKey string) string {
	switch {
	case strings.HasPrefix(stage, "@"):
		if a, ok := stageAreas[stage]; ok {
			return a
		}
		return AreaOther
	case typeKey == projectTypeKey && projectStages[stage] != "":
		return projectStages[stage]
	case typeKey == pageTypeKey:
		return AreaKBDocument
	default:
		return AreaProcess
	}
}

// classify completa area, processi, soglie e permessi della politica.
func (s *Service) classify(p *PolicySummary, procs []procInfo, actor engine.Actor, scope *engine.ConfigScope) {
	p.Processes = []PolicyProcess{}
	p.Area = AreaOf(p.Stage, p.Type)
	if p.Area == AreaProcess || p.Area == AreaKBDocument {
		p.HasOutcomes = true
		for _, pr := range procs {
			if p.typeID != "" && pr.typeID != p.typeID {
				continue
			}
			if ph, ok := hasPhase(pr.phases, p.Stage); ok {
				p.Processes = append(p.Processes, PolicyProcess{Key: pr.key, Name: pr.name, Phase: ph})
			}
		}
	}
	switch p.Area {
	case AreaBudget, AreaTransfer:
		p.Thresholds = ThresholdAmount
	case AreaRisk, AreaException, AreaVuln:
		p.Thresholds = ThresholdRisk
	case AreaProcess, AreaKBDocument:
		// Le soglie sull'importo valgono solo se il modulo del tipo fornisce i fatti (l'importo).
		p.Thresholds = ThresholdNone
		if _, ok := s.facts[p.Type]; ok {
			p.Thresholds = ThresholdAmount
		}
	case AreaOther:
		p.Thresholds = ThresholdAny
	case AreaTestAccept:
		// Si decide sui fatti del progetto (condizione libera), non su soglie.
		p.Thresholds = ThresholdNone
	default:
		p.Thresholds = ThresholdNone
	}
	p.FactType = p.Type
	if p.Area == AreaTestAccept {
		p.FactType = projectTypeKey
	}
	// Senza un tipo solo (budget e trasferimenti riguardano richieste e progetti) la condizione libera usa i dati
	// comuni ai tipi coinvolti.
	if p.Type == "" {
		p.FactTypes = commonFactTypes[p.Area]
	}
	p.NeedsSteps = p.Area != AreaBudget && p.Area != AreaTransfer
	subject := ""
	if p.Area == AreaKBDocument {
		subject = "kb_document"
	}
	p.Perm = AdminPerm(p.Stage, subject, p.Type)
	p.CanEdit = CanAdministerIn(scope, actor, p.ID, p.Stage, subject, p.Type)
}

// managersOf: «Lo gestisce». Prima i responsabili veri dell'iter e dell'area delle approvazioni
// (incarichi di gestore); se non ce ne sono, ripiega sui ruoli che concedono il permesso d'area, come
// prima. fallback tiene i ruoli già calcolati per permesso, per non rifarli a ogni iter.
func managersOf(ctx context.Context, tx pgx.Tx, policyID, perm string, fallback map[string][]Manager) ([]Manager, error) {
	rows, err := policysql.New(tx).PolicyManagers(ctx, policyID)
	if err != nil {
		return nil, err
	}
	own := make([]Manager, 0, len(rows))
	for _, r := range rows {
		own = append(own, Manager{Owner: true, Kind: r.Kind, Name: r.Name, People: int(r.People)})
	}
	if len(own) > 0 {
		return own, nil
	}
	if _, ok := fallback[perm]; !ok {
		if fallback[perm], err = managers(ctx, tx, perm); err != nil {
			return nil, err
		}
	}
	return fallback[perm], nil
}

// managers: ruoli che concedono il permesso (senza «*», salvo che serva tenant.admin o che
// nessun altro ruolo lo conceda) e gruppi che hanno uno di quei ruoli.
func managers(ctx context.Context, tx pgx.Tx, perm string) ([]Manager, error) {
	rows, err := policysql.New(tx).OrgRoles(ctx)
	if err != nil {
		return nil, err
	}
	type role struct {
		id, name string
		perms    []string
	}
	all := make([]role, 0, len(rows))
	for _, r := range rows {
		all = append(all, role{r.ID, r.Name, r.Permissions})
	}
	pick := func(p string) []role {
		var out []role
		for _, r := range all {
			if slices.Contains(r.perms, p) {
				out = append(out, r)
			}
		}
		return out
	}
	chosen := []role{}
	if perm != "" {
		chosen = pick(perm)
	}
	if len(chosen) == 0 {
		chosen = pick("*")
	}
	out := []Manager{}
	ids := []string{}
	for _, r := range chosen {
		out = append(out, Manager{Kind: "role", Name: r.name})
		ids = append(ids, r.id)
	}
	groups, err := policysql.New(tx).RoleHolderGroups(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		out = append(out, Manager{Kind: "group", Name: g})
	}
	return out, nil
}

// summaryFromRow converte una riga delle query delle politiche (tutte con le stesse colonne).
func summaryFromRow(r policysql.ActivePoliciesRow) PolicySummary {
	return PolicySummary{ID: r.ID, Name: r.Name, Stage: r.Stage, Type: r.TypeKey, typeID: r.TypeID, Version: int(r.Version),
		UpdatedAt: r.UpdatedAt, UpdatedBy: r.UpdatedByName, OpenRequests: int(r.OpenRequests)}
}

// Policies elenca le politiche attive con il «dove», chi le amministra e se l'attore può modificarle.
func (s *Service) Policies(ctx context.Context, tx pgx.Tx, actor engine.Actor, f PolicyFilter) ([]PolicySummary, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	procs, err := loadProcesses(ctx, tx)
	if err != nil {
		return nil, err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	rows, err := policysql.New(tx).ActivePolicies(ctx, sqlval.OptionalString(f.Stage))
	if err != nil {
		return nil, err
	}
	list := make([]PolicySummary, 0, len(rows))
	for _, r := range rows {
		list = append(list, summaryFromRow(r))
	}
	out := []PolicySummary{}
	mgr := map[string][]Manager{}
	for _, p := range list {
		s.classify(&p, procs, actor, scope)
		if f.Area != "" && p.Area != f.Area {
			continue
		}
		if f.Process != "" && !slices.ContainsFunc(p.Processes, func(x PolicyProcess) bool { return x.Key == f.Process }) {
			continue
		}
		if p.ManagedBy, err = managersOf(ctx, tx, p.ID, p.Perm, mgr); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// summary legge una politica (anche non attiva) e la classifica; lock la blocca per il salvataggio.
func (s *Service) summary(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, lock bool) (*PolicySummary, []procInfo, error) {
	if !engine.IsUUID(id) {
		return nil, nil, engine.ErrNotFound
	}
	var p PolicySummary
	q := policysql.New(tx)
	if lock {
		row, err := q.PolicyByIDForUpdate(ctx, id)
		if err == nil {
			p = summaryFromRow(policysql.ActivePoliciesRow(row))
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, engine.ErrNotFound
		} else if err != nil {
			return nil, nil, err
		}
	} else {
		row, err := q.PolicyByID(ctx, id)
		if err == nil {
			p = summaryFromRow(policysql.ActivePoliciesRow(row))
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, engine.ErrNotFound
		} else if err != nil {
			return nil, nil, err
		}
	}
	procs, err := loadProcesses(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, nil, err
	}
	s.classify(&p, procs, actor, scope)
	if p.ManagedBy, err = managersOf(ctx, tx, p.ID, p.Perm, map[string][]Manager{}); err != nil {
		return nil, nil, err
	}
	return &p, procs, nil
}

// phasesFor: fasi dei processi del tipo, nell'ordine dei processi, senza ripetizioni.
func phasesFor(procs []procInfo, typeID string) []string {
	out := []string{}
	for _, pr := range procs {
		if typeID != "" && pr.typeID != typeID {
			continue
		}
		for _, ph := range pr.phases {
			if _, ok := hasPhase(out, ph); !ok {
				out = append(out, ph)
			}
		}
	}
	return out
}

// PolicyByID legge una politica con le regole e i nomi leggibili.
func (s *Service) PolicyByID(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*PolicyDetail, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	sum, procs, err := s.summary(ctx, tx, actor, id, false)
	if err != nil {
		return nil, err
	}
	raw, err := policysql.New(tx).PolicyRules(ctx, id)
	if err != nil {
		return nil, err
	}
	d := &PolicyDetail{PolicySummary: *sum, Phases: []string{}}
	if err := json.Unmarshal(raw, &d.Rules); err != nil {
		return nil, err
	}
	normalize(&d.Rules)
	if d.HasOutcomes {
		d.Phases = phasesFor(procs, sum.typeID)
	}
	if d.Names, err = approverNames(ctx, tx, d.Rules.Rules); err != nil {
		return nil, err
	}
	if d.Ambiguous, err = ambiguousBodies(ctx, tx, d.Rules.Rules); err != nil {
		return nil, err
	}
	return d, nil
}

// normalize: passi e approvatori mai nulli nel JSON.
func normalize(p *Policy) {
	if p.Rules == nil {
		p.Rules = []Rule{}
	}
	for i := range p.Rules {
		if p.Rules[i].Steps == nil {
			p.Rules[i].Steps = []Step{}
		}
		for j := range p.Rules[i].Steps {
			if p.Rules[i].Steps[j].Approvers == nil {
				p.Rules[i].Steps[j].Approvers = []Approver{}
			}
			// Un passo senza scelta vale «devono firmare tutti» (così il confronto con le versioni di prima
			// non segnala un cambiamento che non c'è).
			p.Rules[i].Steps[j].Mode = stepMode(p.Rules[i].Steps[j])
		}
	}
}

// ApproverKey è la chiave dell'approvatore nella mappa dei nomi.
func ApproverKey(a Approver) string {
	switch {
	case a.Role != "":
		return "role:" + a.Role
	case a.Body != "":
		return "body:" + a.Body
	case a.Group != "":
		return "group:" + a.Group
	default:
		return "member:" + a.Member
	}
}

// approverRefs raccoglie i riferimenti agli approvatori citati dalle regole, divisi per tipo.
type approverRefs struct {
	roles, bodies, members, groups []string
}

// collectApproverRefs elenca ruoli, organi, gruppi e persone citati dalle regole, nell'ordine in cui compaiono.
func collectApproverRefs(rules [][]Rule) approverRefs {
	var roles, bodies, members, groups []string
	for _, rs := range rules {
		for _, r := range rs {
			for _, st := range r.Steps {
				for _, a := range st.Approvers {
					switch {
					case a.Role != "":
						roles = append(roles, a.Role)
					case a.Body != "":
						bodies = append(bodies, a.Body)
					case a.Group != "":
						groups = append(groups, a.Group)
					case engine.IsUUID(a.Member):
						members = append(members, a.Member)
					}
				}
			}
		}
	}
	return approverRefs{roles: roles, bodies: bodies, members: members, groups: groups}
}

// approverNames: nomi leggibili di ruoli, organi e persone citati dalle regole. Un riferimento
// che non esiste più resta senza nome (l'interfaccia lo segnala).
func approverNames(ctx context.Context, tx pgx.Tx, rules ...[]Rule) (map[string]string, error) {
	refs := collectApproverRefs(rules)
	roles, bodies, members, groups := refs.roles, refs.bodies, refs.members, refs.groups
	out := map[string]string{}
	q := policysql.New(tx)
	if len(roles) > 0 {
		rows, err := q.RoleNames(ctx, roles)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out["role:"+sqlval.Deref(r.Key)] = r.Name
		}
	}
	// Un organo preciso ha il suo nome (anche se archiviato: resta riconoscibile); un tipo, i nomi
	// degli organi attivi di quel tipo.
	if len(bodies) > 0 {
		rows, err := q.BodyNames(ctx, bodies)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out["body:"+r.K] = r.N
		}
	}
	if len(members) > 0 {
		rows, err := q.MemberNames(ctx, members)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out["member:"+r.ID] = r.DisplayName
		}
	}
	if len(groups) > 0 {
		rows, err := q.GroupNames(ctx, groups)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out["group:"+r.ID] = r.Name
		}
	}
	return out, nil
}

// Choice è un ruolo o un organo che si può scegliere come approvatore.
type Choice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Approvers: ruoli sugli oggetti e organi di governance, ognuno per sé (due organi dello
// stesso tipo sono due scelte), con il nome leggibile. Le persone si cercano con GET /api/v1/members.
func Approvers(ctx context.Context, tx pgx.Tx, actor engine.Actor) (roles, bodies, groups []Choice, err error) {
	if !canRead(actor) {
		return nil, nil, nil, engine.ErrForbidden
	}
	q := policysql.New(tx)
	roleRows, err := q.ObjectRoleChoices(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	roles = make([]Choice, 0, len(roleRows))
	for _, r := range roleRows {
		roles = append(roles, Choice{Key: sqlval.Deref(r.Key), Name: r.Name})
	}
	bodyRows, err := q.BodyChoices(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	bodies = make([]Choice, 0, len(bodyRows))
	for _, r := range bodyRows {
		bodies = append(bodies, Choice{Key: r.ID, Name: r.Name})
	}
	// Anche i gruppi si scelgono come approvatori.
	groupRows, err := q.GroupChoices(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	groups = make([]Choice, 0, len(groupRows))
	for _, r := range groupRows {
		groups = append(groups, Choice{Key: r.ID, Name: r.Name})
	}
	return roles, bodies, groups, nil
}

// ---------------------------------------------------------------------------
// Anteprima, salvataggio e storico

// Change è un cambiamento da mostrare in «Cosa cambia se pubblichi»: un codice con i parametri,
// che l'interfaccia scrive in frasi nella lingua di chi guarda.
//
//   - rule_added, rule_removed: {when, steps}
//   - threshold_changed: {before, after, steps_before?, steps_after?}
//   - steps_changed: {when, steps_before, steps_after}
//   - outcome_changed: {outcome, before, after}
//   - open_requests: {count}, le approvazioni già aperte restano con le regole di prima
//   - none: nessun cambiamento
//
// when, before e after sono condizioni di una regola (When); steps sono i passi come elenchi di
// nomi leggibili (un elenco per passo, gli approvatori del passo in parallelo).
type Change struct {
	Code string `json:"code"`
	// Params: parametri di traduzione, con chiavi diverse per ogni code (vedi sopra): restano una mappa.
	Params map[string]any `json:"params,omitempty"`
}

// Preview è l'anteprima di una modifica.
type Preview struct {
	Changes      []Change `json:"changes"`
	OpenRequests int      `json:"open_requests"`
	Version      int      `json:"version"`
}

func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// stepNames: i passi come elenchi di nomi leggibili.
func stepNames(steps []Step, names map[string]string) [][]string {
	out := [][]string{}
	for _, st := range steps {
		row := []string{}
		for _, a := range st.Approvers {
			n := names[ApproverKey(a)]
			if n == "" {
				n = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(ApproverKey(a), "role:"), "body:"), "group:"), "member:")
			}
			row = append(row, n)
		}
		out = append(out, row)
	}
	return out
}

// diffPolicies confronta due versioni delle regole. Le soglie si appaiano prima per condizione
// uguale, poi nell'ordine; le altre sono aggiunte o tolte.
func diffPolicies(before, after Policy, names map[string]string, outcomes bool) []Change {
	out := []Change{}
	if outcomes {
		out = append(out, diffOutcomes(before, after)...)
	}
	pair, used := pairRules(before, after)
	for i, a := range after.Rules {
		out = append(out, diffRule(before, a, pair[i], names)...)
	}
	for j, b := range before.Rules {
		if !used[j] {
			out = append(out, Change{"rule_removed", map[string]any{"when": b.When, "steps": stepNames(b.Steps, names)}})
		}
	}
	return out
}

// diffOutcomes elenca gli esiti (approva, respingi, rinvia) che cambiano fase.
func diffOutcomes(before, after Policy) []Change {
	out := []Change{}
	for _, o := range []struct{ k, b, a string }{
		{"approve", before.Outcomes.Approve, after.Outcomes.Approve},
		{"reject", before.Outcomes.Reject, after.Outcomes.Reject},
		{"defer", before.Outcomes.Defer, after.Outcomes.Defer},
	} {
		if !strings.EqualFold(o.b, o.a) {
			out = append(out, Change{"outcome_changed", map[string]any{"outcome": o.k, "before": o.b, "after": o.a}})
		}
	}
	return out
}

// pairRules appaia ogni regola nuova a una di prima: pair[i] è l'indice della regola di prima, -1 se è nuova;
// used segna quelle di prima già appaiate.
func pairRules(before, after Policy) (pair []int, used []bool) {
	pair = make([]int, len(after.Rules)) // indice della regola di prima, -1 = nuova
	used = make([]bool, len(before.Rules))
	for i, a := range after.Rules {
		pair[i] = -1
		for j, b := range before.Rules {
			if !used[j] && sameJSON(a.When, b.When) {
				pair[i], used[j] = j, true
				break
			}
		}
	}
	// Le soglie rimaste si appaiano nell'ordine: è una soglia cambiata, non una tolta e una aggiunta.
	var free []int
	for j := range before.Rules {
		if !used[j] {
			free = append(free, j)
		}
	}
	for i := range after.Rules {
		if pair[i] < 0 && len(free) > 0 {
			pair[i], used[free[0]] = free[0], true
			free = free[1:]
		}
	}
	return pair, used
}

// diffRule descrive i cambiamenti di una regola nuova rispetto alla sua gemella di prima (j, o -1 se è aggiunta).
func diffRule(before Policy, a Rule, j int, names map[string]string) []Change {
	var out []Change
	for k, step := range a.Steps {
		wasIndependent := j >= 0 && k < len(before.Rules[j].Steps) && before.Rules[j].Steps[k].Independent
		if wasIndependent != step.Independent {
			out = append(out, Change{"step_independence_changed", map[string]any{"when": a.When, "step": k + 1, "after": step.Independent}})
		}
	}
	switch {
	case j < 0:
		out = append(out, Change{"rule_added", map[string]any{"when": a.When, "steps": stepNames(a.Steps, names)}})
	case !sameJSON(a.When, before.Rules[j].When):
		p := map[string]any{"before": before.Rules[j].When, "after": a.When}
		if !sameJSON(a.Steps, before.Rules[j].Steps) {
			p["steps_before"], p["steps_after"] = stepNames(before.Rules[j].Steps, names), stepNames(a.Steps, names)
		}
		out = append(out, Change{"threshold_changed", p})
	case !sameJSON(a.Steps, before.Rules[j].Steps):
		sb, sa := stepNames(before.Rules[j].Steps, names), stepNames(a.Steps, names)
		if !sameJSON(sb, sa) {
			out = append(out, Change{"steps_changed", map[string]any{"when": a.When, "steps_before": sb, "steps_after": sa}})
		}
		// La scelta «tutti» / «ne basta uno» cambiata su un passo che c'era già.
		for k := range a.Steps {
			if k < len(before.Rules[j].Steps) && stepMode(a.Steps[k]) != stepMode(before.Rules[j].Steps[k]) {
				out = append(out, Change{"step_mode_changed", map[string]any{"when": a.When, "step": k + 1, "names": sa[k],
					"before": stepMode(before.Rules[j].Steps[k]), "after": stepMode(a.Steps[k])}})
			}
		}
	}
	return out
}

// prepare legge la politica, controlla il permesso e valida le regole nuove.
func (s *Service) prepare(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, next *Policy, lock bool) (*PolicySummary, Policy, error) {
	sum, procs, err := s.summary(ctx, tx, actor, id, lock)
	if err != nil {
		return nil, Policy{}, err
	}
	if !sum.CanEdit {
		return nil, Policy{}, engine.ErrForbidden
	}
	var before Policy
	raw, err := policysql.New(tx).PolicyRules(ctx, id)
	if err != nil {
		return nil, Policy{}, err
	}
	if err := json.Unmarshal(raw, &before); err != nil {
		return nil, Policy{}, err
	}
	normalize(&before)
	normalize(next)
	if next.DueDays < 0 || next.DueDays > maxDueDays {
		return nil, Policy{}, engine.InvalidParams("validation.who_approves.due_days", "due_days", map[string]any{"max": maxDueDays},
			"la scadenza va da 0 (nessuna) a %d giorni lavorativi", maxDueDays)
	}
	if !sum.HasOutcomes {
		next.Outcomes = before.Outcomes
	}
	if err := checkPolicy(ctx, tx, sum, phasesFor(procs, sum.typeID), next); err != nil {
		return nil, Policy{}, err
	}
	if err := s.checkCommonFacts(ctx, tx, actor, sum, next.Rules); err != nil {
		return nil, Policy{}, err
	}
	return sum, before, nil
}

// PreviewPolicy dice cosa cambierebbe salvando le regole indicate, comprese le approvazioni già
// aperte con la politica (restano con le regole di prima).
func (s *Service) PreviewPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, next Policy) (*Preview, error) {
	sum, before, err := s.prepare(ctx, tx, actor, id, &next, false)
	if err != nil {
		return nil, err
	}
	names, err := approverNames(ctx, tx, before.Rules, next.Rules)
	if err != nil {
		return nil, err
	}
	pv := &Preview{Changes: diffPolicies(before, next, names, sum.HasOutcomes), OpenRequests: sum.OpenRequests, Version: sum.Version}
	if before.DueDays != next.DueDays {
		pv.Changes = append(pv.Changes, Change{"due_days_changed", map[string]any{"before": before.DueDays, "after": next.DueDays}})
	}
	if len(pv.Changes) == 0 {
		pv.Changes = append(pv.Changes, Change{Code: "none"})
	} else if sum.OpenRequests > 0 {
		pv.Changes = append(pv.Changes, Change{"open_requests", map[string]any{"count": sum.OpenRequests}})
	}
	// Ruoli che le richieste aperte non hanno: l'approvazione si fermerebbe all'apertura.
	gaps, err := roleGaps(ctx, tx, sum.typeID, next)
	if err != nil {
		return nil, err
	}
	pv.Changes = append(pv.Changes, gaps...)
	// Passi che sugli elementi già aperti non avrebbero nessuno (organo, persona o gruppo senza chi decide).
	empties, err := stepGaps(ctx, tx, sum.typeID, next)
	if err != nil {
		return nil, err
	}
	pv.Changes = append(pv.Changes, empties...)
	return pv, nil
}

// snapshot copia la versione in vigore delle politiche scelte in approval_policy_versions e ne
// aumenta il numero: si chiama subito prima di scrivere le regole nuove.
func snapshot(ctx context.Context, tx pgx.Tx, memberID, id string) error {
	q := policysql.New(tx)
	member := sqlval.OptionalString(memberID)
	if err := q.SnapshotPolicyByID(ctx, policysql.SnapshotPolicyByIDParams{ID: id, MemberID: member}); err != nil {
		return err
	}
	return q.BumpPolicyByID(ctx, policysql.BumpPolicyByIDParams{ID: id, MemberID: member})
}

// RecordStageVersion conserva la versione in vigore delle politiche attive con lo stage
// indicato prima che un modulo ne riscriva le regole dalle sue pagine (rischi, deroghe,
// vulnerabilità, gate), così lo storico resta completo e le richieste aperte restano con le
// regole di prima.
func RecordStageVersion(ctx context.Context, tx pgx.Tx, memberID, stage string) error {
	q := policysql.New(tx)
	member := sqlval.OptionalString(memberID)
	if err := q.SnapshotPoliciesByStage(ctx, policysql.SnapshotPoliciesByStageParams{Stage: stage, MemberID: member}); err != nil {
		return err
	}
	return q.BumpPoliciesByStage(ctx, policysql.BumpPoliciesByStageParams{Stage: stage, MemberID: member})
}

// SavePolicy salva le regole: version è quella letta (ErrPolicyChanged se nel frattempo è
// cambiata). Il «prima» va nello storico, la versione aumenta, l'audit approval.policy.update
// ha le regole di prima e di dopo.
func (s *Service) SavePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, version int, next Policy) (*PolicyDetail, error) {
	sum, before, err := s.prepare(ctx, tx, actor, id, &next, true)
	if err != nil {
		return nil, err
	}
	if version != sum.Version {
		return nil, ErrPolicyChanged
	}
	if err := snapshot(ctx, tx, actor.MemberID, id); err != nil {
		return nil, err
	}
	if err := publicationCoverage(ctx, tx, actor, next); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(next)
	if err := policysql.New(tx).SetPolicyRules(ctx, policysql.SetPolicyRulesParams{ID: id, Rules: raw}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.policy.update", EntityType: "approval_policy", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, policyUpdateAudit{
		Stage: sum.Stage, Type: sum.Type, VersionBefore: sum.Version, Version: sum.Version + 1,
		Before: &policyRulesAudit{sum.Name, before}, After: &policyRulesAudit{sum.Name, next}}); err != nil {
		return nil, err
	}
	return s.PolicyByID(ctx, tx, actor, id)
}

// CreateStagePolicy crea la politica di un'area che nasce alla prima modifica (accettazione dei
// rischi, deroghe ai requisiti, eccezioni sulle vulnerabilità, deroghe ai gate di rilascio).
func (s *Service) CreateStagePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, stage string, next Policy) (*PolicyDetail, error) {
	name, ok := creatableStages[stage]
	if !ok {
		return nil, engine.InvalidParams("validation.who_approves.stage_not_creatable", "stage", map[string]any{"stage": stage}, "la politica %q non si crea da qui", stage)
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if !CanAdministerIn(scope, actor, "", stage, "", "") {
		return nil, engine.ErrForbidden
	}
	exists, err := policysql.New(tx).ActiveStagePolicyExists(ctx, stage)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrPolicyChanged
	}
	sum := &PolicySummary{Stage: stage}
	s.classify(sum, nil, actor, scope)
	normalize(&next)
	next.Outcomes = Policy{}.Outcomes
	if err := checkPolicy(ctx, tx, sum, nil, &next); err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := publicationCoverage(ctx, tx, actor, next); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(next)
	if err := policysql.New(tx).InsertStagePolicy(ctx, policysql.InsertStagePolicyParams{ID: id, Name: name, Stage: stage, Rules: raw,
		UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.policy.update", EntityType: "approval_policy", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		policyCreateAudit{Stage: stage, Version: 1, After: &policyRulesAudit{name, next}}); err != nil {
		return nil, err
	}
	return s.PolicyByID(ctx, tx, actor, id)
}

// PolicyVersion è una versione nello storico.
type PolicyVersion struct {
	Version    int             `json:"version"`
	Current    bool            `json:"current"`
	By         *string         `json:"by"` // chi l'ha scritta (nullo per quella nata con il modulo)
	At         *time.Time      `json:"at"`
	ReplacedBy *string         `json:"replaced_by"`
	ReplacedAt *time.Time      `json:"replaced_at"`
	Rules      json.RawMessage `json:"rules"`
}

// PolicyHistory: la versione in vigore e quelle sostituite, dalla più recente.
func (s *Service) PolicyHistory(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) ([]PolicyVersion, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	rows, err := policysql.New(tx).PolicyHistory(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]PolicyVersion, 0, len(rows))
	for _, r := range rows {
		v := PolicyVersion{Version: int(r.Version), Current: r.Current, By: r.ByName, At: r.At, ReplacedBy: r.ReplacedByName, Rules: r.Rules}
		if r.ReplacedAt.Valid {
			t := r.ReplacedAt.Time
			v.ReplacedAt = &t
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, engine.ErrNotFound
	}
	for i := range out {
		out[i].Rules = withStepModes(out[i].Rules)
	}
	return out, nil
}

// withStepModes: le versioni scritte prima che i passi avessero un modo non lo dicono; si legge «tutti», come per la
// versione in vigore, così «Torna a questa versione» ripristina esattamente le regole che si vedono.
// Tocca solo i passi: il resto del documento resta com'è.
func withStepModes(raw json.RawMessage) json.RawMessage {
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil || doc["rules"] == nil {
		return raw
	}
	var rules []map[string]json.RawMessage
	if json.Unmarshal(doc["rules"], &rules) != nil {
		return raw
	}
	for _, r := range rules {
		var steps []map[string]json.RawMessage
		if r["steps"] == nil || json.Unmarshal(r["steps"], &steps) != nil {
			continue
		}
		for _, st := range steps {
			var m string
			_ = json.Unmarshal(st["mode"], &m)
			if m != ModeAny {
				st["mode"] = json.RawMessage(`"` + ModeAll + `"`)
			}
		}
		b, err := json.Marshal(steps)
		if err != nil {
			return raw
		}
		r["steps"] = b
	}
	b, err := json.Marshal(rules)
	if err != nil {
		return raw
	}
	doc["rules"] = b
	if b, err = json.Marshal(doc); err != nil {
		return raw
	}
	return b
}

// requestRules: le regole con cui la richiesta si è aperta. Se la politica è cambiata dopo, la
// versione della richiesta sta nello storico; altrimenti (o per le richieste nate prima delle
// versioni) valgono le regole attuali.
func requestRules(ctx context.Context, tx pgx.Tx, requestID, policyID string) ([]byte, error) {
	return policysql.New(tx).RequestRules(ctx, policysql.RequestRulesParams{RequestID: requestID, PolicyID: policyID})
}
