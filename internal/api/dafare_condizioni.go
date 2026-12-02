package api

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
)

// «Da fare» → «Condizioni da soddisfare» (verifica di usabilità, G12): le condizioni delle approvazioni
// di cui chi guarda è responsabile, la più urgente prima. Ogni voce apre la richiesta, dove la si segna
// come soddisfatta (approval/condizioni.go).
func (s *Server) todoConditions(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *todoResponse, full bool) (bool, error) {
	items, err := s.approvals.MyConditions(ctx, tx, actor, todoLimit+1)
	if err != nil {
		return false, err
	}
	more := len(items) > todoLimit
	if more {
		items = items[:todoLimit]
	}
	out.Counts.Conditions = len(items)
	if full {
		out.Conditions = items
	} else {
		out.Conditions = []approval.ConditionTodo{}
	}
	return more, nil
}
