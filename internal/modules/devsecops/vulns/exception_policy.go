package vulns

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------------
// Politica di approvazione delle eccezioni

// ExceptionPolicy è la politica: regole in ordine, vince la prima con la soglia vera.
type ExceptionPolicy struct {
	ID    string          `json:"id"`
	Rules []approval.Rule `json:"rules"`
}

// GetExceptionPolicy legge la politica (regole vuote se non è configurata).
func (s *Service) GetExceptionPolicy(ctx context.Context, tx pgx.Tx) (*ExceptionPolicy, error) {
	p := &ExceptionPolicy{Rules: []approval.Rule{}}
	row, err := vulnsql.New(tx).ExceptionPolicy(ctx, PolicyVulnException)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	p.ID = row.ID
	var pol approval.Policy
	if err := json.Unmarshal(row.Rules, &pol); err != nil {
		return nil, err
	}
	if pol.Rules != nil {
		p.Rules = pol.Rules
	}
	return p, nil
}

// UpdateExceptionPolicy salva la politica. Ogni regola ha almeno un passo con approvatori
// esistenti: un'eccezione non si approva da sola.
func (s *Service) UpdateExceptionPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, rules []approval.Rule) (*ExceptionPolicy, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if err := validateExceptionRules(ctx, tx, rules); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(struct {
		Rules []approval.Rule `json:"rules"`
	}{rules})
	// Storico di «Chi approva»: la versione in vigore resta per le richieste già aperte.
	if err := approval.RecordStageVersion(ctx, tx, actor.MemberID, PolicyVulnException); err != nil {
		return nil, err
	}
	q := vulnsql.New(tx)
	updated, err := q.UpdateExceptionPolicyRules(ctx, vulnsql.UpdateExceptionPolicyRulesParams{Stage: PolicyVulnException, Rules: raw})
	if err != nil {
		return nil, err
	}
	if updated == 0 {
		if err := q.InsertExceptionPolicy(ctx, vulnsql.InsertExceptionPolicyParams{ID: db.NewID(), Stage: PolicyVulnException, Rules: raw}); err != nil {
			return nil, err
		}
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_exception_policy", "approval_policy", "", struct {
		Rules int `json:"rules"`
	}{len(rules)}); err != nil {
		return nil, err
	}
	return s.GetExceptionPolicy(ctx, tx)
}

func validateExceptionRules(ctx context.Context, tx pgx.Tx, rules []approval.Rule) error {
	if len(rules) == 0 || len(rules) > 10 {
		return engine.Required("rules", "servono da 1 a 10 regole")
	}
	for i, r := range rules {
		if r.When.AmountGT != nil || r.When.AmountLTE != nil || r.When.Driver != "" {
			return engine.InvalidParams("validation.devsecops.rule_score_only", "rules", map[string]any{"rule": i + 1}, "regola %d: valgono solo le soglie sul punteggio (1 bassa … 4 critica)", i+1)
		}
		if len(r.Steps) == 0 {
			return engine.InvalidParams("validation.devsecops.rule_needs_step", "rules", map[string]any{"rule": i + 1}, "regola %d: serve almeno un passo di approvazione", i+1)
		}
		for j, st := range r.Steps {
			if err := validateRuleStep(ctx, tx, i, j, st); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateRuleStep controlla gli approvatori del passo j della regola i (indici da zero).
func validateRuleStep(ctx context.Context, tx pgx.Tx, i, j int, st approval.Step) error {
	if len(st.Approvers) == 0 {
		return engine.InvalidParams("validation.devsecops.rule_step_no_approvers", "rules", map[string]any{"rule": i + 1, "step": j + 1}, "regola %d, passo %d: senza approvatori", i+1, j+1)
	}
	for _, a := range st.Approvers {
		n := 0
		for _, v := range []string{a.Role, a.Body, a.Member} {
			if v != "" {
				n++
			}
		}
		if n != 1 {
			return engine.InvalidParams("validation.devsecops.rule_approver_kind", "rules", map[string]any{"rule": i + 1, "step": j + 1}, "regola %d, passo %d: ogni approvatore è un ruolo, un organo o una persona", i+1, j+1)
		}
		ok, err := approverExists(ctx, tx, a)
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound("rules", "", "regola %d, passo %d: approvatore inesistente", i+1, j+1)
		}
	}
	return nil
}
