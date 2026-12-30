// Package together è la catena sola per budget e richiesta.
//
// Se l'organizzazione approva insieme, chi approva il budget approva anche la richiesta, una volta sola:
//   - se la richiesta entra nella fase che chiede un'approvazione e il suo budget è già stato approvato dalla
//     catena, l'approvazione si chiude subito (Note, registrata nel motore con Together);
//   - se la richiesta è già in attesa quando il budget viene approvato, si chiude allo stesso modo (Close).
//
// Nessuno viene saltato in silenzio: si salta solo il passo il cui approvatore (stesso ruolo, stesso organo o
// stessa persona) ha già approvato il budget; gli altri passi restano da decidere e la richiesta li aspetta,
// con una nota nella cronologia e nel registro («approval.together_partial») che dice chi è coperto e chi resta.
//
// Per prudenza vale solo se la catena del budget ha avuto almeno una decisione di approvazione di una persona:
// un budget approvato senza passi (nessuna politica, regola senza passi) non copre la richiesta. Una revisione
// successiva del budget resta un'approvazione a sé; un budget respinto non cambia nulla alla richiesta.
package together

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/finance/internal/allocsql"
)

// Note è la nota «Approvata insieme al budget…» se la richiesta si approva già con il budget; vuota altrimenti.
func Note(ctx context.Context, tx pgx.Tx, elementID string) (approval.Together, error) {
	b, err := allocsql.New(tx).BudgetApprovedTogether(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return approval.Together{}, nil
	}
	if err != nil {
		return approval.Together{}, err
	}
	return approval.Together{Note: text(b.FiscalYear, int(b.Version), b.ApprovedAt), RequestID: b.ApprovalRequestID}, nil
}

func text(fy string, version int, at *time.Time) string {
	if at == nil {
		return fmt.Sprintf("Approvata insieme al budget %s · v%d", fy, version)
	}
	return fmt.Sprintf("Approvata insieme al budget %s · v%d il %s", fy, version, at.Format("02/01/2006"))
}

// Close chiude con la nota la richiesta in attesa, se il budget appena approvato dalla sua catena la copre.
func Close(ctx context.Context, tx pgx.Tx, ap *approval.Service, actor engine.Actor, requestType, budgetID string) error {
	b, err := allocsql.New(tx).BudgetTogetherCover(ctx, allocsql.BudgetTogetherCoverParams{RequestType: requestType, BudgetID: budgetID})
	if err != nil || !b.Covers {
		return err
	}
	_, err = ap.CloseTogether(ctx, tx, actor, b.ElementID, b.ApprovalRequestID, text(b.FiscalYear, int(b.Version), b.ApprovedAt))
	return err
}
