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

// requireRead: gli iter li legge chi legge gli elementi e chi ha l'incarico di gestirli, anche senza altri ruoli.
func requireRead(ctx context.Context, tx pgx.Tx, a engine.Actor) error {
	if a.Has("element.read") || a.Has(permTenantAdmin) {
		return nil
	}
	return engine.RequireAnyConfigureArea(ctx, tx, a, engine.AreaApprovals)
}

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
	if err := requireRead(ctx, tx, actor); err != nil {
		return nil, err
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
	if err := requireRead(ctx, tx, actor); err != nil {
		return nil, err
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

// ---------------------------------------------------------------------------
// Anteprima, salvataggio e storico

// La scelta «nessuna firma» di una regola (Rule.Automatic) vale solo per i cancelli di fase del progetto, dove c'è un
// altro controllo al posto della firma: i documenti richiesti, già approvati uno per uno. Qui si legge la scelta;
// quando aprire il cancello lo decide il modulo dei progetti.

// Automatic dice se la regola applicabile a questo caso non chiede firme.
func (s *Service) Automatic(ctx context.Context, tx pgx.Tx, el *engine.Element, policyStage string, f Facts) (bool, error) {
	_, p, err := policyFor(ctx, tx, policyStage, el.TypeID)
	if err != nil || p == nil || !slices.ContainsFunc(p.Rules, func(r Rule) bool { return r.Automatic }) {
		return false, err
	}
	rule, ok, err := s.match(ctx, tx, el, p.Rules, f)
	return ok && rule.Automatic, err
}

// HasAutomatic dice se qualche regola attiva della politica non chiede firme: senza, chi controlla i cancelli a
// intervalli non ha niente da guardare.
func HasAutomatic(ctx context.Context, tx pgx.Tx, policyStage string) (bool, error) {
	return policysql.New(tx).HasAutomaticRule(ctx, policyStage)
}
