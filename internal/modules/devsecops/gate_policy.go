package devsecops

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops/internal/gatesql"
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

var ruleKinds = []string{RuleRequirements, RuleVulnerabilities, RuleChangeApproved, RuleWindow, RuleChecks, RuleTests, RuleCodeQuality, RuleAcceptance, RuleSectest, RuleCondition}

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

type BlackoutPeriod struct {
	From  string `json:"from"` // AAAA-MM-GG
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
}

type WindowParams struct {
	Days      []int            `json:"days"` // 1 = lunedì … 7 = domenica; vuoto = tutti
	From      string           `json:"from"` // HH:MM
	To        string           `json:"to"`
	Timezone  string           `json:"timezone"`
	Blackouts []BlackoutPeriod `json:"blackouts"`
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
		mk(RuleWindow, false, "warn", WindowParams{Days: []int{1, 2, 3, 4, 5}, From: "08:00", To: "18:00", Timezone: "Europe/Rome", Blackouts: []BlackoutPeriod{}}),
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
	r.ID = Clip(r.ID, 40)
	if r.ID == "" {
		r.ID = newRuleID()
	}
	r.Label = Clip(r.Label, 200)
	bad := func(format string, a ...any) error {
		return engine.InvalidParams("validation.devsecops.gate_rule_invalid", field, map[string]any{"rule": i + 1, "detail": fmt.Sprintf(format, a...)}, "regola %d: "+format, append([]any{i + 1}, a...)...)
	}
	var out any
	switch r.Kind {
	case RuleRequirements:
		var p struct{}
		if err := StrictDecode(r.Params, &p); err != nil {
			return r, bad("parametri non validi")
		}
		out = p
	case RuleVulnerabilities:
		var p vulnParams
		if err := StrictDecode(r.Params, &p); err != nil {
			return r, bad("parametri non validi")
		}
		if p.Severity != "critical" && p.Severity != "high" && p.Severity != "medium" {
			return r, bad("la gravità è critical (critiche), high (critiche e alte) o medium (critiche, alte e medie)")
		}
		if p.MaxAgeDays < 0 || p.MaxAgeDays > 3650 || len(p.Sources) > 32 {
			return r, bad("età massima tra 0 e 3650 giorni e fino a 32 fonti")
		}
		for i, k := range p.Sources {
			p.Sources[i] = strings.ToLower(strings.TrimSpace(k))
			if p.Sources[i] == "" || len(k) > 120 {
				return r, bad("indica nomi di fonti validi")
			}
		}
		if p.MaxAgeDays > 0 || p.RequireDigest || len(p.Sources) > 0 {
			p.RequireReport = true
		}
		if p.Max < 0 || p.Max > 100000 {
			return r, bad("il numero tollerato va da 0 a 100000")
		}
		out = p
	case RuleChangeApproved:
		var p changeParams
		if err := StrictDecode(r.Params, &p); err != nil {
			return r, bad("parametri non validi")
		}
		ph := []string{}
		for _, x := range p.Phases {
			if x = Clip(x, 100); x != "" && !slices.Contains(ph, x) {
				ph = append(ph, x)
			}
		}
		switch p.ServiceNow {
		case "", SNApprovalAccept, SNApprovalRequire:
		default:
			return r, bad("l'approvazione di ServiceNow è accept (basta), require (serve) o vuota (non conta)")
		}
		// Senza fasi basta l'autorizzazione del change, ma solo se il change è richiesto.
		if len(ph) == 0 && r.Enabled && p.ServiceNow == "" && !p.RequireChange {
			return r, bad("scegli almeno una fase in cui il change è approvato, oppure chiedi sempre un change autorizzato")
		}
		p.Phases = ph
		out = p
	case RuleWindow:
		var p WindowParams
		if err := StrictDecode(r.Params, &p); err != nil {
			return r, bad("parametri non validi")
		}
		for _, d := range p.Days {
			if d < 1 || d > 7 {
				return r, bad("i giorni vanno da 1 (lunedì) a 7 (domenica)")
			}
		}
		slices.Sort(p.Days)
		p.Days = slices.Compact(p.Days)
		if p.Days == nil {
			p.Days = []int{}
		}
		for _, hm := range []string{p.From, p.To} {
			if _, err := time.Parse("15:04", hm); err != nil {
				return r, bad("gli orari sono nel formato HH:MM")
			}
		}
		if p.Timezone == "" {
			p.Timezone = "Europe/Rome"
		}
		if _, err := time.LoadLocation(p.Timezone); err != nil {
			return r, bad("fuso orario sconosciuto: %s", p.Timezone)
		}
		bo := []BlackoutPeriod{}
		for _, b := range p.Blackouts {
			if b.From == "" && b.To == "" {
				continue
			}
			f, e1 := time.Parse(time.DateOnly, b.From)
			t, e2 := time.Parse(time.DateOnly, b.To)
			if e1 != nil || e2 != nil || t.Before(f) {
				return r, bad("un blocco ha date non valide (AAAA-MM-GG, dal non dopo al)")
			}
			b.Label = Clip(b.Label, 120)
			bo = append(bo, b)
		}
		if len(bo) > 50 {
			return r, bad("al massimo 50 blocchi")
		}
		p.Blackouts = bo
		out = p
	case RuleChecks:
		var p checksParams
		if err := StrictDecode(r.Params, &p); err != nil {
			return r, bad("parametri non validi")
		}
		if p.MaxAgeDays < 0 || p.MaxAgeDays > 3650 {
			return r, bad("età dei controlli non valida")
		}
		names := []string{}
		for _, n := range p.Names {
			if n = strings.ToLower(Clip(n, 60)); n != "" && !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
		if len(names) == 0 && r.Enabled {
			return r, bad("scegli almeno un controllo della pipeline")
		}
		p.Names = names
		out = p
	case RuleTests:
		var p TestsParams
		if err := StrictDecode(r.Params, &p); err != nil {
			return r, bad("parametri non validi")
		}
		if p.MaxFailed < 0 || p.MaxFailed > 100000 || p.MaxOpenDefects < 0 || p.MaxOpenDefects > 100000 {
			return r, bad("i numeri tollerati vanno da 0 a 100000")
		}
		if p.MaxBlocked != nil && (*p.MaxBlocked < 0 || *p.MaxBlocked > 100000) {
			return r, bad("i bloccati tollerati vanno da 0 a 100000")
		}
		if p.MinExecutedPct < 0 || p.MinExecutedPct > 100 {
			return r, bad("la percentuale minima di eseguiti va da 0 a 100")
		}
		switch p.DefectsSeverity {
		case "", "critical", "high", "medium", "low":
		default:
			return r, bad("la gravità dei difetti è critical, high, medium, low o vuota (non contano)")
		}
		out = p
	case RuleAcceptance:
		var p acceptanceParams
		if err := StrictDecode(r.Params, &p); err != nil {
			return r, bad("parametri non validi")
		}
		for _, k := range p.Kinds {
			if !slices.Contains(acceptanceKinds, k) {
				return r, bad("tipo di ciclo %q sconosciuto", k)
			}
		}
		p.When = strings.TrimSpace(p.When)
		if _, err := engine.ParseCondition(p.When); err != nil {
			return r, bad("condizione non valida: %v", err)
		}
		out = p
	case RuleCodeQuality:
		var p qualityParams
		if err := StrictDecode(r.Params, &p); err != nil {
			return r, bad("parametri non validi")
		}
		if p.MaxAgeDays < 0 || p.MaxAgeDays > 3650 {
			return r, bad("l'età massima dell'analisi va da 0 (non conta) a 3650 giorni")
		}
		out = p
	case RuleSectest:
		p, msg := normSectestParams(r.Params)
		if msg != "" {
			return r, bad("%s", msg)
		}
		out = p
	case RuleCondition:
		var p conditionParams
		if err := StrictDecode(r.Params, &p); err != nil {
			return r, bad("parametri non validi")
		}
		p.When = strings.TrimSpace(p.When)
		if p.On == "" {
			p.On = "application"
		}
		if p.On != "application" && p.On != "request" {
			return r, bad("la condizione vale sull'applicazione o sulla richiesta")
		}
		if p.When == "" && r.Enabled {
			return r, bad("scrivi la condizione")
		}
		if _, err := engine.ParseCondition(p.When); err != nil {
			return r, bad("condizione non valida: %v", err)
		}
		out = p
	}
	raw, _ := json.Marshal(out)
	r.Params = raw
	_ = now
	return r, nil
}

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
	if !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	env = strings.ToLower(strings.TrimSpace(env))
	if env != GateWildcard {
		env = NormEnv(env)
	}
	if env == "" {
		return nil, engine.Required("environment", "indica l'ambiente")
	}
	if in.Mode != "off" && in.Mode != "warn" && in.Mode != "block" {
		return nil, engine.InvalidCode("validation.devsecops.gate_mode", "mode", "la modalità è off, warn o block")
	}
	if len(in.Rules) > maxGateRules {
		return nil, engine.InvalidParams("validation.devsecops.gate_rules_too_many", "rules", map[string]any{"max": maxGateRules}, "al massimo %d regole", maxGateRules)
	}
	if in.OverrideHours == 0 {
		in.OverrideHours = 24
	}
	if in.OverrideHours < 1 || in.OverrideHours > 720 {
		return nil, engine.OutOfRange("override_hours", 1, 720, "la durata di un override va da 1 a 720 ore")
	}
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
	raw, _ := json.Marshal(rules)
	// Versione: il «prima» finisce nello storico; se nulla è cambiato non nasce una versione nuova.
	prev, err := currentPolicyRow(ctx, tx, env)
	if err != nil {
		return nil, err
	}
	var version int32
	gq := gatesql.New(tx)
	if prev != nil {
		if prev.same(in.Mode, raw, in.OverrideEnabled, in.OverrideHours) {
			version = prev.version
		} else {
			version = prev.version + 1
			if err := archivePolicyRow(ctx, tx, actor, env, prev, false); err != nil {
				return nil, err
			}
		}
	} else if version, err = gq.NextPolicyVersion(ctx, env); err != nil {
		return nil, err
	}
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

// DeleteGatePolicy toglie le regole di un ambiente: il gate lo lascia passare.
func (s *Service) DeleteGatePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, env string) error {
	if !CanConfigure(actor) {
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

// ---------------------------------------------------------------------------
// Approvatori degli override: politica "@gate_override" del motore delle approvazioni, un
// approvatore per passo, in sequenza (come le deroghe). Chi chiede l'override non lo approva.

// GateApprover è un approvatore: un membro preciso o un ruolo sull'applicazione.
type GateApprover struct {
	Member string `json:"member,omitempty"`
	Role   string `json:"role,omitempty"`
	Name   string `json:"name,omitempty"`
}

func loadApprovers(ctx context.Context, tx pgx.Tx) ([]GateApprover, error) {
	out := []GateApprover{}
	gq := gatesql.New(tx)
	raw, err := gq.ApproverPolicyRules(ctx, gateOverrideStage)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var p approval.Policy
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if len(p.Rules) == 0 {
		return out, nil
	}
	for _, st := range p.Rules[0].Steps {
		for _, a := range st.Approvers {
			g := GateApprover{Member: a.Member, Role: a.Role}
			switch {
			case a.Member != "":
				g.Name, _ = gq.MemberDisplayName(ctx, a.Member)
			case a.Role != "":
				g.Name, _ = gq.RoleName(ctx, a.Role)
			}
			out = append(out, g)
		}
	}
	return out, nil
}

// SaveApprovers salva chi approva gli override.
func (s *Service) SaveApprovers(ctx context.Context, tx pgx.Tx, actor engine.Actor, in []GateApprover) ([]GateApprover, error) {
	if !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if len(in) > 6 {
		return nil, engine.InvalidCode("validation.devsecops.approvers_too_many", "approvers", "al massimo 6 passi di approvazione")
	}
	steps := []approval.Step{}
	gq := gatesql.New(tx)
	for i, a := range in {
		if (a.Member == "") == (a.Role == "") {
			return nil, engine.InvalidParams("validation.devsecops.approver_choice", "approvers", map[string]any{"n": i + 1}, "approvatore %d: scegli un membro oppure un ruolo", i+1)
		}
		var ok bool
		var err error
		if a.Member != "" {
			ok, err = gq.MemberIsActive(ctx, a.Member)
		} else {
			ok, err = gq.ObjectRoleExists(ctx, a.Role)
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.NotFound("approvers", "", "approvatore %d inesistente", i+1)
		}
		steps = append(steps, approval.Step{Approvers: []approval.Approver{{Member: a.Member, Role: a.Role}}})
	}
	if len(steps) == 0 {
		if err := gq.DeleteApproverPolicy(ctx, gateOverrideStage); err != nil {
			return nil, err
		}
	} else {
		raw, _ := json.Marshal(gateApproverPolicy{Rules: []approval.Rule{{Steps: steps}}})
		// Storico di «Chi approva»: la versione in vigore resta per le richieste già aperte.
		if err := approval.RecordStageVersion(ctx, tx, actor.MemberID, gateOverrideStage); err != nil {
			return nil, err
		}
		updated, err := gq.UpdateApproverPolicy(ctx, gatesql.UpdateApproverPolicyParams{Stage: gateOverrideStage, Rules: raw})
		if err != nil {
			return nil, err
		}
		if updated == 0 {
			if err := gq.InsertApproverPolicy(ctx, gatesql.InsertApproverPolicyParams{ID: db.NewID(), Stage: gateOverrideStage, Rules: raw}); err != nil {
				return nil, err
			}
		}
	}
	if err := gateAuditPayload(ctx, tx, actor, "devsecops.gate_approvers", "approval_policy", "", gateApproversAudit{Steps: len(steps)}); err != nil {
		return nil, err
	}
	return loadApprovers(ctx, tx)
}

// ---------------------------------------------------------------------------
// Versioni delle regole di un ambiente («Torna a questa»).

// gateApproverPolicy è la politica salvata in approval_policies.rules, nella forma letta da approval.Policy.
type gateApproverPolicy struct {
	Rules []approval.Rule `json:"rules"`
}

type policyRow struct {
	version         int32
	mode            string
	rules           []byte
	overrideEnabled bool
	overrideHours   int32
	by              *string
	at              time.Time
}

// same: le regole salvate sono identiche a quelle in vigore (a parità di contenuto, non di testo JSON).
func (r *policyRow) same(mode string, rules []byte, overrideEnabled bool, overrideHours int) bool {
	if r.mode != mode || r.overrideEnabled != overrideEnabled || int(r.overrideHours) != overrideHours {
		return false
	}
	// Mappe perché si confronta il contenuto di parametri che hanno forma diversa a seconda del tipo di regola.
	var a, b []map[string]any
	if json.Unmarshal(r.rules, &a) != nil || json.Unmarshal(rules, &b) != nil {
		return false
	}
	// L'id di una regola nuova lo assegna il server a ogni salvataggio: non conta per dire «è cambiato qualcosa».
	for _, l := range [][]map[string]any{a, b} {
		for _, m := range l {
			delete(m, "id")
		}
	}
	return reflect.DeepEqual(a, b)
}

func currentPolicyRow(ctx context.Context, tx pgx.Tx, env string) (*policyRow, error) {
	r, err := gatesql.New(tx).CurrentPolicy(ctx, env)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &policyRow{version: r.Version, mode: r.Mode, rules: r.Rules, overrideEnabled: r.OverrideEnabled, overrideHours: r.OverrideHours, by: r.UpdatedBy, at: r.UpdatedAt}, nil
}

// archivePolicyRow copia la versione in vigore nello storico, sostituita da chi agisce ora.
func archivePolicyRow(ctx context.Context, tx pgx.Tx, actor engine.Actor, env string, r *policyRow, removed bool) error {
	return gatesql.New(tx).ArchivePolicyVersion(ctx, gatesql.ArchivePolicyVersionParams{Environment: env, Version: r.version, Mode: r.mode, Rules: r.rules,
		OverrideEnabled: r.overrideEnabled, OverrideHours: r.overrideHours, CreatedBy: r.by, CreatedAt: &r.at,
		ReplacedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), Removed: removed})
}

// GatePolicyVersion è una versione delle regole di un ambiente.
type GatePolicyVersion struct {
	Version         int             `json:"version"`
	Current         bool            `json:"current"`
	Removed         bool            `json:"removed"`
	By              *string         `json:"by"`
	At              *time.Time      `json:"at"`
	ReplacedBy      *string         `json:"replaced_by"`
	ReplacedAt      *time.Time      `json:"replaced_at"`
	Mode            string          `json:"mode"`
	Rules           json.RawMessage `json:"rules"`
	OverrideEnabled bool            `json:"override_enabled"`
	OverrideHours   int             `json:"override_hours"`
}

// GatePolicyHistory: la versione in vigore (se c'è) e quelle sostituite, dalla più recente.
func (s *Service) GatePolicyHistory(ctx context.Context, tx pgx.Tx, actor engine.Actor, env string, page *HistoryPage) ([]GatePolicyVersion, error) {
	if !actor.Has(PermRead) && !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	env = strings.ToLower(strings.TrimSpace(env))
	if err := page.Count(ctx, tx, `from (select version from gate_policies where environment=$1 union all select version from gate_policy_versions where environment=$1) h`, env); err != nil {
		return nil, err
	}
	// Testuale: la pagina (limit e offset) si compone a runtime con page.window, condiviso con le altre cronologie.
	rows, err := tx.Query(ctx, `
  select p.version, true, false, m.display_name, p.updated_at, null::text, null::timestamptz, p.mode, p.rules, p.override_enabled, p.override_hours
		from gate_policies p left join members m on m.tenant_id = p.tenant_id and m.id = p.updated_by
		where p.environment = $1
		union all
		select v.version, false, v.removed, cm.display_name, v.created_at, rm.display_name, v.replaced_at, v.mode, v.rules, v.override_enabled, v.override_hours
		from gate_policy_versions v
		left join members cm on cm.tenant_id = v.tenant_id and cm.id = v.created_by
		left join members rm on rm.tenant_id = v.tenant_id and rm.id = v.replaced_by
		where v.environment = $1
		order by 1 desc`+page.Window(""), env)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GatePolicyVersion])
}
