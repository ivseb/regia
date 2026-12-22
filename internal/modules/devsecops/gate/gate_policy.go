package gate

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/strictjson"
)

// Gate di rilascio (docs/development/devsecops.md): le regole si configurano per
// ambiente, da Configurazione → Gate di rilascio. Ogni regola ha un tipo, un livello (block:
// se non è soddisfatta il gate fallisce; warn: avvisa soltanto) e i suoi parametri.

// Tipi di regola.
const (
	RuleRequirements    = "requirements"    // requisiti di progetto verificati o con deroga valida
	RuleVulnerabilities = "vulnerabilities" // CVE critiche o alte
	RuleChangeApproved  = "change_approved" // il change è autorizzato, o la sua richiesta è in una fase approvata
	RuleWindow          = "window"          // finestra di rilascio e blocchi
	RuleCondition       = "condition"       // condizione libera sui fatti
	RuleChecks          = "checks"          // controlli della pipeline superati
	RuleTests           = "tests"           // test del change (ALM in lettura, poi test management)
	RuleCodeQuality     = "code_quality"    // quality gate di Sonar (connettore in lettura)
	RuleAcceptance      = "acceptance"      // UAT firmato dal business (gate_acceptance.go)
	// RuleSectest (gate_sectest.go): il test di sicurezza concluso, senza rilievi bloccanti aperti.
	GateWildcard        = "*"              // ambiente: tutti gli altri
	gateOverrideStage   = "@gate_override" // approval_policies.stage
	gateOverrideSubject = "gate_override"  // approval_requests.subject
	maxGateRules        = 30
)

var ruleKinds = []string{RuleRequirements, RuleVulnerabilities, RuleChangeApproved, RuleWindow, RuleChecks, RuleTests, RuleCodeQuality, RuleAcceptance, RuleSectest, RuleCodeFindings, RuleCondition}

// GateRule è una regola di un ambiente.
type GateRule struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Enabled bool            `json:"enabled"`
	Level   string          `json:"level"` // block | warn
	Label   string          `json:"label,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Parametri delle regole.
type vulnParams struct {
	MaxAgeDays    int      `json:"max_age_days,omitempty"`
	RequireDigest bool     `json:"require_digest,omitempty"`
	Sources       []string `json:"sources,omitempty"`
	Severity      string   `json:"severity"`       // critical | high (critiche e alte) | medium (critiche, alte e medie)
	OnlyFixable   bool     `json:"only_fixable"`   // solo con correzione disponibile
	Max           int      `json:"max"`            // quante se ne tollerano
	RequireReport bool     `json:"require_report"` // senza scansione il gate fallisce
}

type changeParams struct {
	Phases        []string `json:"phases"`
	RequireChange bool     `json:"require_change"`
	// ServiceNow dice come conta l'approvazione della change request letta da ServiceNow
	// (connettore in sola lettura): "" non conta, "accept" basta al posto della fase della
	// richiesta (e un rifiuto blocca), "require" serve sempre, insieme alla fase se indicata.
	ServiceNow string `json:"servicenow,omitempty"`
}

// Modi dell'approvazione di ServiceNow nella regola change_approved.
const (
	SNApprovalAccept  = "accept"
	SNApprovalRequire = "require"
)

// WindowParams sono i parametri della regola «finestra di rilascio»: giorni e ore consentiti nel fuso
// indicato, periodi di blocco e le eccezioni per il change autorizzato o di emergenza.
type WindowParams struct {
	Days      []int                 `json:"days"` // 1 = lunedì … 7 = domenica; vuoto = tutti
	From      string                `json:"from"` // HH:MM
	To        string                `json:"to"`
	Timezone  string                `json:"timezone"`
	Blackouts []plan.BlackoutPeriod `json:"blackouts"`
	// Finestra del change. UseChangeWindow: un change autorizzato con una sua finestra passa
	// dentro quella finestra, anche fuori da giorni e ore standard, e non fuori. EmergencyIgnoresWindow:
	// un change di emergenza autorizzato passa a qualsiasi ora. EmergencyIgnoresBlackout: lo stesso per i
	// blocchi dei rilasci (spento di default).
	UseChangeWindow          bool `json:"use_change_window,omitempty"`
	EmergencyIgnoresWindow   bool `json:"emergency_ignores_window,omitempty"`
	EmergencyIgnoresBlackout bool `json:"emergency_ignores_blackout,omitempty"`
}

type conditionParams struct {
	When string `json:"when"`
	On   string `json:"on"` // application | request
}

type checksParams struct {
	RequireCommit bool     `json:"require_commit,omitempty"`
	MaxAgeDays    int      `json:"max_age_days,omitempty"`
	Names         []string `json:"names"`
}

// TestsParams sono le soglie della regola sui test del change. Si contano i test pianificati
// nei test set del numero di change (stato attuale di ciascuno) e i difetti aperti collegati.
type TestsParams struct {
	MaxFailed       int    `json:"max_failed"`       // falliti tollerati
	MaxBlocked      *int   `json:"max_blocked"`      // bloccati tollerati; nil = non contano
	MinExecutedPct  int    `json:"min_executed_pct"` // eseguiti sul totale (senza i non applicabili), 0-100
	DefectsSeverity string `json:"defects_severity"` // critical | high | medium | low; "" = i difetti non contano
	MaxOpenDefects  int    `json:"max_open_defects"` // difetti aperti tollerati dalla gravità indicata in su
	RequireResults  bool   `json:"require_results"`  // senza test del change il gate fallisce
}

// GatePolicy sono le regole di un ambiente.
type GatePolicy struct {
	ID              string     `json:"id"`
	Environment     string     `json:"environment"`
	Mode            string     `json:"mode"` // off | warn | block
	Rules           []GateRule `json:"rules"`
	OverrideEnabled bool       `json:"override_enabled"`
	OverrideHours   int        `json:"override_hours"`
	UpdatedAt       *time.Time `json:"updated_at,omitempty"`
}

func newRuleID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// StrictDecode legge i parametri di una regola rifiutando i campi sconosciuti, così un refuso nella
// configurazione non lascia la regola silenziosamente senza effetto. Parametri vuoti o null valgono «{}».
func StrictDecode(raw json.RawMessage, dst any) error {
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	return strictjson.Unmarshal(raw, dst)
}

// DefaultGateRules: le regole proposte per un ambiente nuovo (tutte avvisano soltanto, finché
// il tenant non le porta a block).
func DefaultGateRules(production bool) []GateRule {
	mk := func(kind string, enabled bool, level string, p any) GateRule {
		raw, _ := json.Marshal(p)
		return GateRule{ID: newRuleID(), Kind: kind, Enabled: enabled, Level: level, Params: raw}
	}
	rules := []GateRule{
		mk(RuleRequirements, production, "block", struct{}{}),
		mk(RuleVulnerabilities, true, "block", vulnParams{Severity: "high", OnlyFixable: true, Max: 0, RequireReport: false}),
		mk(RuleChangeApproved, production, "block", changeParams{Phases: []string{}, RequireChange: true}),
		mk(RuleWindow, false, "warn", WindowParams{Days: []int{1, 2, 3, 4, 5}, From: "08:00", To: "18:00", Timezone: "Europe/Rome", Blackouts: []plan.BlackoutPeriod{}}),
		mk(RuleChecks, false, "block", checksParams{Names: []string{}}),
	}
	return rules
}

// normRule controlla e normalizza una regola.
func normRule(r GateRule, i int, now time.Time) (GateRule, error) {
	field := fmt.Sprintf("rules[%d]", i)
	if !slices.Contains(ruleKinds, r.Kind) {
		return r, engine.InvalidValue(field, "regola %d: tipo %q sconosciuto", i+1, r.Kind)
	}
	if r.Level != "block" && r.Level != "warn" {
		return r, engine.InvalidParams("validation.devsecops.gate_rule_level", field, map[string]any{"rule": i + 1}, "regola %d: il livello è block o warn", i+1)
	}
	r.ID = core.Clip(r.ID, 40)
	if r.ID == "" {
		r.ID = newRuleID()
	}
	r.Label = core.Clip(r.Label, 200)
	bad := func(format string, a ...any) error {
		return engine.InvalidParams("validation.devsecops.gate_rule_invalid", field, map[string]any{"rule": i + 1, "detail": fmt.Sprintf(format, a...)}, "regola %d: "+format, append([]any{i + 1}, a...)...)
	}
	out, err := normRuleParams(r, bad)
	if err != nil {
		return r, err
	}
	raw, _ := json.Marshal(out)
	r.Params = raw
	_ = now
	return r, nil
}

// ruleBadFunc costruisce l'errore di validazione di una regola.
type ruleBadFunc func(format string, a ...any) error

// normRuleParams sceglie la normalizzazione dei parametri in base al tipo di regola.
func normRuleParams(r GateRule, bad ruleBadFunc) (any, error) {
	switch r.Kind {
	case RuleRequirements:
		var p struct{}
		if err := StrictDecode(r.Params, &p); err != nil {
			return nil, bad("parametri non validi")
		}
		return p, nil
	case RuleVulnerabilities:
		return normVulnRuleParams(r, bad)
	case RuleChangeApproved:
		return normChangeRuleParams(r, bad)
	case RuleWindow:
		return normWindowRuleParams(r, bad)
	case RuleChecks:
		return normChecksRuleParams(r, bad)
	case RuleTests:
		return normTestsRuleParams(r, bad)
	case RuleAcceptance:
		return normAcceptanceRuleParams(r, bad)
	case RuleCodeQuality:
		return normQualityRuleParams(r, bad)
	case RuleCodeFindings:
		return normCodeFindingsParams(r, bad)
	case RuleSectest:
		p, msg := normSectestParams(r.Params)
		if msg != "" {
			return nil, bad("%s", msg)
		}
		return p, nil
	case RuleCondition:
		return normConditionRuleParams(r, bad)
	}
	return nil, nil
}

func normVulnRuleParams(r GateRule, bad ruleBadFunc) (any, error) {
	var p vulnParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, bad("parametri non validi")
	}
	if p.Severity != "critical" && p.Severity != "high" && p.Severity != "medium" {
		return nil, bad("la gravità è critical (critiche), high (critiche e alte) o medium (critiche, alte e medie)")
	}
	if p.MaxAgeDays < 0 || p.MaxAgeDays > 3650 || len(p.Sources) > 32 {
		return nil, bad("età massima tra 0 e 3650 giorni e fino a 32 fonti")
	}
	for i, k := range p.Sources {
		p.Sources[i] = strings.ToLower(strings.TrimSpace(k))
		if p.Sources[i] == "" || len(k) > 120 {
			return nil, bad("indica nomi di fonti validi")
		}
	}
	if p.MaxAgeDays > 0 || p.RequireDigest || len(p.Sources) > 0 {
		p.RequireReport = true
	}
	if p.Max < 0 || p.Max > 100000 {
		return nil, bad("il numero tollerato va da 0 a 100000")
	}
	return p, nil
}

func normChangeRuleParams(r GateRule, bad ruleBadFunc) (any, error) {
	var p changeParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, bad("parametri non validi")
	}
	ph := []string{}
	for _, x := range p.Phases {
		if x = core.Clip(x, 100); x != "" && !slices.Contains(ph, x) {
			ph = append(ph, x)
		}
	}
	switch p.ServiceNow {
	case "", SNApprovalAccept, SNApprovalRequire:
	default:
		return nil, bad("l'approvazione di ServiceNow è accept (basta), require (serve) o vuota (non conta)")
	}
	// Senza fasi basta l'autorizzazione del change, ma solo se il change è richiesto.
	if len(ph) == 0 && r.Enabled && p.ServiceNow == "" && !p.RequireChange {
		return nil, bad("scegli almeno una fase in cui il change è approvato, oppure chiedi sempre un change autorizzato")
	}
	p.Phases = ph
	return p, nil
}

func normWindowRuleParams(r GateRule, bad ruleBadFunc) (any, error) {
	var p WindowParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, bad("parametri non validi")
	}
	for _, d := range p.Days {
		if d < 1 || d > 7 {
			return nil, bad("i giorni vanno da 1 (lunedì) a 7 (domenica)")
		}
	}
	slices.Sort(p.Days)
	p.Days = slices.Compact(p.Days)
	if p.Days == nil {
		p.Days = []int{}
	}
	for _, hm := range []string{p.From, p.To} {
		if _, err := time.Parse("15:04", hm); err != nil {
			return nil, bad("gli orari sono nel formato HH:MM")
		}
	}
	if p.Timezone == "" {
		p.Timezone = "Europe/Rome"
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return nil, bad("fuso orario sconosciuto: %s", p.Timezone)
	}
	bo := []plan.BlackoutPeriod{}
	for _, b := range p.Blackouts {
		if b.From == "" && b.To == "" {
			continue
		}
		f, e1 := time.Parse(time.DateOnly, b.From)
		t, e2 := time.Parse(time.DateOnly, b.To)
		if e1 != nil || e2 != nil || t.Before(f) {
			return nil, bad("un blocco ha date non valide (AAAA-MM-GG, dal non dopo al)")
		}
		b.Label = core.Clip(b.Label, 120)
		bo = append(bo, b)
	}
	if len(bo) > 50 {
		return nil, bad("al massimo 50 blocchi")
	}
	p.Blackouts = bo
	return p, nil
}

func normChecksRuleParams(r GateRule, bad ruleBadFunc) (any, error) {
	var p checksParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, bad("parametri non validi")
	}
	if p.MaxAgeDays < 0 || p.MaxAgeDays > 3650 {
		return nil, bad("età dei controlli non valida")
	}
	names := []string{}
	for _, n := range p.Names {
		if n = strings.ToLower(core.Clip(n, 60)); n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	if len(names) == 0 && r.Enabled {
		return nil, bad("scegli almeno un controllo della pipeline")
	}
	p.Names = names
	return p, nil
}

func normTestsRuleParams(r GateRule, bad ruleBadFunc) (any, error) {
	var p TestsParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, bad("parametri non validi")
	}
	if p.MaxFailed < 0 || p.MaxFailed > 100000 || p.MaxOpenDefects < 0 || p.MaxOpenDefects > 100000 {
		return nil, bad("i numeri tollerati vanno da 0 a 100000")
	}
	if p.MaxBlocked != nil && (*p.MaxBlocked < 0 || *p.MaxBlocked > 100000) {
		return nil, bad("i bloccati tollerati vanno da 0 a 100000")
	}
	if p.MinExecutedPct < 0 || p.MinExecutedPct > 100 {
		return nil, bad("la percentuale minima di eseguiti va da 0 a 100")
	}
	switch p.DefectsSeverity {
	case "", "critical", "high", "medium", "low":
	default:
		return nil, bad("la gravità dei difetti è critical, high, medium, low o vuota (non contano)")
	}
	return p, nil
}

func normAcceptanceRuleParams(r GateRule, bad ruleBadFunc) (any, error) {
	var p acceptanceParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, bad("parametri non validi")
	}
	for _, k := range p.Kinds {
		if !slices.Contains(acceptanceKinds, k) {
			return nil, bad("tipo di ciclo %q sconosciuto", k)
		}
	}
	p.When = strings.TrimSpace(p.When)
	if _, err := engine.ParseCondition(p.When); err != nil {
		return nil, bad("condizione non valida: %v", err)
	}
	return p, nil
}

func normQualityRuleParams(r GateRule, bad ruleBadFunc) (any, error) {
	var p qualityParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, bad("parametri non validi")
	}
	if p.MaxAgeDays < 0 || p.MaxAgeDays > 3650 {
		return nil, bad("l'età massima dell'analisi va da 0 (non conta) a 3650 giorni")
	}
	return p, nil
}

func normConditionRuleParams(r GateRule, bad ruleBadFunc) (any, error) {
	var p conditionParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, bad("parametri non validi")
	}
	p.When = strings.TrimSpace(p.When)
	if p.On == "" {
		p.On = "application"
	}
	if p.On != "application" && p.On != "request" {
		return nil, bad("la condizione vale sull'applicazione o sulla richiesta")
	}
	if p.When == "" && r.Enabled {
		return nil, bad("scrivi la condizione")
	}
	if _, err := engine.ParseCondition(p.When); err != nil {
		return nil, bad("condizione non valida: %v", err)
	}
	return p, nil
}

// LoadPolicies legge le politiche del cancello di tutti gli ambienti, con le regole già decodificate;
// senza politiche restituisce un elenco vuoto.
func LoadPolicies(ctx context.Context, tx pgx.Tx) ([]GatePolicy, error) {
	rows, err := gatesql.New(tx).Policies(ctx)
	if err != nil {
		return nil, err
	}
	out := []GatePolicy{}
	for _, r := range rows {
		at := r.UpdatedAt
		p := GatePolicy{ID: r.ID, Environment: r.Environment, Mode: r.Mode, OverrideEnabled: r.OverrideEnabled, OverrideHours: int(r.OverrideHours),
			UpdatedAt: &at, Rules: []GateRule{}}
		if err := json.Unmarshal(r.Rules, &p.Rules); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// policyFor sceglie la politica dell'ambiente: quella con il suo nome, altrimenti "*".
func policyFor(ps []GatePolicy, env string) *GatePolicy {
	env = strings.ToLower(env)
	for i := range ps {
		if ps[i].Environment == env {
			return &ps[i]
		}
	}
	for i := range ps {
		if ps[i].Environment == GateWildcard {
			return &ps[i]
		}
	}
	return nil
}

// SaveGatePolicy salva le regole di un ambiente (o di "*").
func (s *Service) SaveGatePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, env string, in GatePolicy) (*GatePolicy, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	env, err := validateGatePolicyInput(env, &in)
	if err != nil {
		return nil, err
	}
	rules, err := s.normalizedGateRules(in)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(rules)
	version, err := nextGatePolicyVersion(ctx, tx, actor, env, in, raw)
	if err != nil {
		return nil, err
	}
	gq := gatesql.New(tx)
	// La durata è già stata limitata a 1-720 ore.
	id, err := gq.UpsertPolicy(ctx, gatesql.UpsertPolicyParams{ID: db.NewID(), Environment: env, Mode: in.Mode, Rules: raw,
		OverrideEnabled: in.OverrideEnabled, OverrideHours: int32(in.OverrideHours), UpdatedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), Version: version})
	if err != nil {
		return nil, err
	}
	if err := gateAuditPayload(ctx, tx, actor, "devsecops.gate_policy", "gate_policy", id,
		GatePolicyAudit{Environment: env, Mode: in.Mode, Rules: len(rules), Override: in.OverrideEnabled}); err != nil {
		return nil, err
	}
	ps, err := LoadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	return policyFor(ps, env), nil
}

// validateGatePolicyInput normalizza l'ambiente e verifica modalità, numero di regole e durata
// dell'override (assegnando il default di 24 ore).
func validateGatePolicyInput(env string, in *GatePolicy) (string, error) {
	env = strings.ToLower(strings.TrimSpace(env))
	if env != GateWildcard {
		env = core.NormEnv(env)
	}
	if env == "" {
		return env, engine.Required("environment", "indica l'ambiente")
	}
	if in.Mode != "off" && in.Mode != "warn" && in.Mode != "block" {
		return env, engine.InvalidCode("validation.devsecops.gate_mode", "mode", "la modalità è off, warn o block")
	}
	if len(in.Rules) > maxGateRules {
		return env, engine.InvalidParams("validation.devsecops.gate_rules_too_many", "rules", map[string]any{"max": maxGateRules}, "al massimo %d regole", maxGateRules)
	}
	if in.OverrideHours == 0 {
		in.OverrideHours = 24
	}
	if in.OverrideHours < 1 || in.OverrideHours > 720 {
		return env, engine.OutOfRange("override_hours", 1, 720, "la durata di un override va da 1 a 720 ore")
	}
	return env, nil
}

// normalizedGateRules normalizza le regole e dà un identificatore nuovo a quelle con id ripetuto.
func (s *Service) normalizedGateRules(in GatePolicy) ([]GateRule, error) {
	rules := make([]GateRule, 0, len(in.Rules))
	seen := map[string]bool{}
	now := s.NowUTC()
	for i, r := range in.Rules {
		n, err := normRule(r, i, now)
		if err != nil {
			return nil, err
		}
		if seen[n.ID] {
			n.ID = newRuleID()
		}
		seen[n.ID] = true
		rules = append(rules, n)
	}
	return rules, nil
}

// nextGatePolicyVersion sceglie la versione da salvare. Il «prima» finisce nello storico; se
// nulla è cambiato non nasce una versione nuova.
func nextGatePolicyVersion(ctx context.Context, tx pgx.Tx, actor engine.Actor, env string, in GatePolicy, raw []byte) (int32, error) {
	prev, err := currentPolicyRow(ctx, tx, env)
	if err != nil {
		return 0, err
	}
	var version int32
	if prev != nil {
		if prev.same(in.Mode, raw, in.OverrideEnabled, in.OverrideHours) {
			version = prev.version
		} else {
			version = prev.version + 1
			if err := archivePolicyRow(ctx, tx, actor, env, prev, false); err != nil {
				return 0, err
			}
		}
	} else if version, err = gatesql.New(tx).NextPolicyVersion(ctx, env); err != nil {
		return 0, err
	}
	return version, nil
}

// DeleteGatePolicy toglie le regole di un ambiente: il gate lo lascia passare.
func (s *Service) DeleteGatePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, env string) error {
	if !core.CanConfigure(actor) {
		return engine.ErrForbidden
	}
	env = strings.ToLower(strings.TrimSpace(env))
	prev, err := currentPolicyRow(ctx, tx, env)
	if err != nil {
		return err
	}
	if prev == nil {
		return engine.ErrNotFound
	}
	if err := archivePolicyRow(ctx, tx, actor, env, prev, true); err != nil {
		return err
	}
	if err := gatesql.New(tx).DeletePolicy(ctx, env); err != nil {
		return err
	}
	return gateAuditPayload(ctx, tx, actor, "devsecops.gate_policy_delete", "gate_policy", "", gatePolicyDeleteAudit{Environment: env})
}
