package gate

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/platform/db"
)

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
	if !core.CanConfigure(actor) {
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
