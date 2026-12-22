package requirements

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Deroghe: un requisito che non si realizza per tempo si
// copre con una deroga motivata, con rischio residuo, scadenza e misure compensative.
// L'approvazione passa dal motore delle approvazioni con la politica "@exception" a soglie
// sul punteggio del rischio; chi chiede non approva. In vigore, la deroga copre le celle
// indicate; alla scadenza (o alla revoca) le celle tornano da realizzare e chi segue il
// requisito riceve la notifica.

// RiskLevel è un livello di rischio residuo, configurabile per tenant.
type RiskLevel struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Score int    `json:"score"`
}

// Settings sono le impostazioni delle deroghe.
type Settings struct {
	RiskLevels       []RiskLevel `json:"risk_levels"`
	MaxExceptionDays int         `json:"max_exception_days"`
	ExpiryNoticeDays int         `json:"expiry_notice_days"`
	// OwnerFrom: da dove viene il responsabile dei requisiti nuovi. «element» (predefinito): il responsabile del
	// progetto, della richiesta o del work package; «catalog_team»: il responsabile del team verificatore della
	// voce del catalogo, come il verificatore (se la voce non ha un team si torna a «element»).
	OwnerFrom string `json:"owner_from,omitempty"`
}

// Valori di Settings.OwnerFrom.
const (
	OwnerFromElement     = "element"
	OwnerFromCatalogTeam = "catalog_team"
)

// DefaultRiskLevels sono i livelli di partenza.
var DefaultRiskLevels = []RiskLevel{{"basso", "Basso", 1}, {"medio", "Medio", 2}, {"alto", "Alto", 3}, {"critico", "Critico", 4}}

func loadSettings(ctx context.Context, tx pgx.Tx) (*Settings, error) {
	st := &Settings{RiskLevels: DefaultRiskLevels, MaxExceptionDays: 365, ExpiryNoticeDays: 14, OwnerFrom: OwnerFromElement}
	row, err := reqsql.New(tx).LoadSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	st.MaxExceptionDays, st.ExpiryNoticeDays, st.OwnerFrom = int(row.MaxExceptionDays), int(row.ExpiryNoticeDays), row.OwnerFrom
	return st, json.Unmarshal(row.RiskLevels, &st.RiskLevels)
}

// Settings restituisce le impostazioni delle deroghe del tenant (o quelle di partenza).
func (s *Service) Settings(ctx context.Context, tx pgx.Tx) (*Settings, error) {
	return loadSettings(ctx, tx)
}

func (st *Settings) level(key string) *RiskLevel {
	for i := range st.RiskLevels {
		if st.RiskLevels[i].Key == key {
			return &st.RiskLevels[i]
		}
	}
	return nil
}

// UpdateSettings salva livelli di rischio, durata massima e preavviso (process.admin).
func (s *Service) UpdateSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in Settings) (*Settings, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	if err := checkSettings(&in); err != nil {
		return nil, err
	}
	prev, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Chi non indica da dove viene il responsabile (un client che non conosce l'impostazione) lascia quello di prima.
	switch in.OwnerFrom {
	case "":
		in.OwnerFrom = prev.OwnerFrom
	case OwnerFromElement, OwnerFromCatalogTeam:
	default:
		return nil, engine.InvalidValue("owner_from", "origine del responsabile non ammessa (element, catalog_team)")
	}
	raw, _ := json.Marshal(in.RiskLevels)
	if err := reqsql.New(tx).SaveSettings(ctx, reqsql.SaveSettingsParams{RiskLevels: raw, MaxExceptionDays: int32(in.MaxExceptionDays),
		ExpiryNoticeDays: int32(in.ExpiryNoticeDays), OwnerFrom: in.OwnerFrom, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "requirement_settings.update", "requirement_settings", "", settingsAudit{
		Levels: len(in.RiskLevels), MaxDays: in.MaxExceptionDays, NoticeDays: in.ExpiryNoticeDays, OwnerFrom: in.OwnerFrom, Before: prev}); err != nil {
		return nil, err
	}
	return loadSettings(ctx, tx)
}

// checkSettings controlla livelli di rischio (chiavi, nomi, punteggi crescenti) e limiti di durata e preavviso; pulisce i nomi dei livelli.
func checkSettings(in *Settings) error {
	if len(in.RiskLevels) < 2 || len(in.RiskLevels) > 10 {
		return engine.Required("risk_levels", "servono da 2 a 10 livelli di rischio")
	}
	seen := map[string]bool{}
	for i, l := range in.RiskLevels {
		in.RiskLevels[i].Name = strings.TrimSpace(l.Name)
		if !keyRe.MatchString(l.Key) || seen[l.Key] {
			return engine.InvalidValue("risk_levels", "chiave del livello %q non valida o ripetuta", l.Key)
		}
		seen[l.Key] = true
		if in.RiskLevels[i].Name == "" || l.Score < 0 || l.Score > 100 {
			return engine.OutOfRange("risk_levels", 0, 100, "il livello %s vuole un nome e un punteggio tra 0 e 100", l.Key)
		}
		if i > 0 && l.Score <= in.RiskLevels[i-1].Score {
			return engine.InvalidCode("validation.requirements.risk_levels_order", "risk_levels", "i livelli vanno in ordine di punteggio crescente")
		}
	}
	if in.MaxExceptionDays < 1 || in.MaxExceptionDays > 1095 {
		return engine.OutOfRange("max_exception_days", 1, 1095, "durata massima tra 1 e 1095 giorni")
	}
	if in.ExpiryNoticeDays < 0 || in.ExpiryNoticeDays > 120 {
		return engine.OutOfRange("expiry_notice_days", 0, 120, "preavviso tra 0 e 120 giorni")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Politica di approvazione delle deroghe (approval_policies, stage "@exception")

// Policy è la politica delle deroghe: regole in ordine, vince la prima con la soglia vera.
type Policy struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Rules []approval.Rule `json:"rules"`
}

// GetPolicy legge la politica delle deroghe.
func (s *Service) GetPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Policy, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	p := &Policy{Rules: []approval.Rule{}}
	row, err := reqsql.New(tx).ExceptionPolicy(ctx, PolicyException)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	p.ID, p.Name = row.ID, row.Name
	var pol approval.Policy
	if err := json.Unmarshal(row.Rules, &pol); err != nil {
		return nil, err
	}
	if pol.Rules != nil {
		p.Rules = pol.Rules
	}
	return p, nil
}

// UpdatePolicy salva le regole della politica delle deroghe (process.admin). Ogni regola
// ha almeno un passo con approvatori esistenti: una deroga non si approva da sola.
func (s *Service) UpdatePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, rules []approval.Rule) (*Policy, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	if len(rules) == 0 || len(rules) > 20 {
		return nil, engine.Required("rules", "servono da 1 a 20 regole")
	}
	q := reqsql.New(tx)
	if err := checkExceptionRules(ctx, q, rules); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(map[string]any{"rules": rules})
	// Storico di «Chi approva»: la versione in vigore resta per le richieste già aperte.
	if err := approval.RecordStageVersion(ctx, tx, actor.MemberID, PolicyException); err != nil {
		return nil, err
	}
	updated, err := q.UpdateExceptionPolicy(ctx, reqsql.UpdateExceptionPolicyParams{Stage: PolicyException, Rules: raw})
	if err != nil {
		return nil, err
	}
	if updated == 0 {
		if err := q.InsertExceptionPolicy(ctx, reqsql.InsertExceptionPolicyParams{ID: db.NewID(), TypeKey: ExceptionType, Stage: PolicyException, Rules: raw}); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, actor, "exception_policy.update", "approval_policy", "", policyAudit{Rules: len(rules)}); err != nil {
		return nil, err
	}
	return s.GetPolicy(ctx, tx, actor)
}

// checkExceptionRules controlla le regole di approvazione delle deroghe: solo soglie di rischio, almeno un passo e approvatori esistenti.
func checkExceptionRules(ctx context.Context, q *reqsql.Queries, rules []approval.Rule) error {
	for i, r := range rules {
		if r.When.AmountGT != nil || r.When.AmountLTE != nil || r.When.Driver != "" {
			return engine.InvalidParams("validation.requirements.exception_rule_thresholds", "rules", map[string]any{"rule": i + 1}, "regola %d: per le deroghe valgono solo le soglie risk_lte e risk_gt", i+1)
		}
		if len(r.Steps) == 0 {
			return engine.InvalidParams("validation.policy.rule_no_step", "rules", map[string]any{"rule": i + 1}, "regola %d: serve almeno un passo di approvazione", i+1)
		}
		for j, st := range r.Steps {
			if err := checkRuleStep(ctx, q, i, j, st); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkRuleStep controlla un passo di approvazione: ogni approvatore è un ruolo, un organo o un membro, e deve esistere.
func checkRuleStep(ctx context.Context, q *reqsql.Queries, i, j int, st approval.Step) error {
	if len(st.Approvers) == 0 {
		return engine.InvalidParams("validation.policy.step_no_approvers", "rules", map[string]any{"rule": i + 1, "step": j + 1}, "regola %d, passo %d: senza approvatori", i+1, j+1)
	}
	for _, a := range st.Approvers {
		n := 0
		for _, v := range []string{a.Role, a.Body, a.Member} {
			if v != "" {
				n++
			}
		}
		if n != 1 {
			return engine.InvalidParams("validation.policy.step_approver_kind", "rules", map[string]any{"rule": i + 1, "step": j + 1}, "regola %d, passo %d: ogni approvatore è un ruolo, un organo o un membro", i+1, j+1)
		}
		var ok bool
		var err error
		switch {
		case a.Role != "":
			ok, err = q.ObjectRoleExists(ctx, a.Role)
		case a.Body != "":
			ok, err = q.GovernanceBodyExists(ctx, a.Body)
		default:
			ok, err = q.ActiveMemberExists(ctx, a.Member)
		}
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound("rules", "", "regola %d, passo %d: approvatore %s%s%s inesistente", i+1, j+1, a.Role, a.Body, a.Member)
		}
	}
	return nil
}
