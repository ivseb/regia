package handover

import (
	"context"
	"errors"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/handover"
)

// findingsPerCall sta sotto il massimo di vulnerabilità che si cambiano con una sola azione.
const findingsPerCall = 500

// moveOneByOne passa il lavoro assegnato e le condizioni con le funzioni delle loro aree, che scrivono la storia di ogni
// voce. Una voce che la persona nuova non può ricevere (per esempio perché non la vede) resta dov'è, con il motivo.
func (s *Server) moveOneByOne(ctx context.Context, tx pgx.Tx, actor engine.Actor, h *handover.List, plan *handoverPlan, k string, res *HandoverResult) error {
	for _, it := range h.Items {
		if it.Kind != k {
			continue
		}
		err := s.moveOne(ctx, tx, actor, it, plan.to)
		var why *engine.ValidationError
		switch {
		case err == nil:
			res.Moved[k]++
		case errors.As(err, &why):
			res.Left = append(res.Left, HandoverLeft{ID: it.ID, Code: why.Code, Detail: why.Msg})
		default:
			return err
		}
	}
	return nil
}

func (s *Server) moveOne(ctx context.Context, tx pgx.Tx, actor engine.Actor, it handover.Item, to string) error {
	if it.Kind == handover.KindCondition {
		_, err := s.Approvals.UpdateCondition(ctx, tx, actor, it.ID, approval.ConditionPatch{OwnerID: &to})
		return err
	}
	el, err := s.Engine.Get(ctx, tx, actor, it.ID)
	if err != nil {
		return err
	}
	return s.Work.SetAssigneeOn(ctx, tx, actor, el, to, 0)
}

// moveFindings riassegna le vulnerabilità con la stessa azione della loro pagina.
func (s *Server) moveFindings(ctx context.Context, tx pgx.Tx, actor engine.Actor, h *handover.List, plan *handoverPlan, res *HandoverResult) error {
	ids := []string{}
	for _, it := range h.Items {
		if it.Kind == handover.KindFinding {
			ids = append(ids, it.ID)
		}
	}
	for part := range slices.Chunk(ids, findingsPerCall) {
		out, err := s.DevSecOps.BulkAction(ctx, tx, actor, devsecops.BulkInput{IDs: part, Action: "assign", Assignee: plan.to, Note: plan.reason})
		if err != nil {
			return err
		}
		if out.Changed > 0 {
			res.Moved[handover.KindFinding] += out.Changed
		}
	}
	return nil
}
