package finance

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/finance/internal/together"
)

// Budget e richiesta si approvano con una catena sola (ApprovalTogether, regole nel pacchetto together) o ciascuno con la sua.
const (
	ApprovalTogether = "together"
	ApprovalSeparate = "separate"
)

func (s *Service) togetherNote(ctx context.Context, tx pgx.Tx, el *engine.Element) (approval.Together, error) {
	if st, err := GetBudgetSettings(ctx, tx); err != nil || st.ApprovalMode != ApprovalTogether || el.TypeKey != requestType {
		return approval.Together{}, err
	}
	return together.Note(ctx, tx, el.ID)
}

func (s *Service) closeTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, budgetID string) error {
	if st, err := GetBudgetSettings(ctx, tx); err != nil || st.ApprovalMode != ApprovalTogether {
		return err
	}
	return together.Close(ctx, tx, s.ap, actor, requestType, budgetID)
}
