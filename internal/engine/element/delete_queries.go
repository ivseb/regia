package element

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
)

// DeletionBlocker è un motivo per cui l'elemento non si elimina, con quante righe lo trattengono.
type DeletionBlocker struct {
	Code  string `json:"code"`
	Count int    `json:"count"`
}

// ElementHistoryBlockers conta, per motivo, ciò che dà all'elemento una storia (figli, commenti, allegati,
// approvazioni, ore, evidenze, rilasci); restano solo i motivi con almeno una riga.
func ElementHistoryBlockers(ctx context.Context, tx pgx.Tx, elementID string) ([]DeletionBlocker, error) {
	c, err := elementsql.New(tx).CountElementHistory(ctx, elementID)
	if err != nil {
		return nil, err
	}
	out := []DeletionBlocker{}
	for _, b := range []DeletionBlocker{
		{"children", int(c.Children)}, {"comments", int(c.Comments)}, {"attachments", int(c.Attachments)},
		{"approvals", int(c.Approvals)}, {"work_logs", int(c.WorkLogs)}, {"evidence", int(c.Evidence)},
		{"deployments", int(c.Deployments)},
	} {
		if b.Count > 0 {
			out = append(out, b)
		}
	}
	return out, nil
}

// CountElementRelations conta i collegamenti dell'elemento, in entrata e in uscita.
func CountElementRelations(ctx context.Context, tx pgx.Tx, elementID string) (int, error) {
	n, err := elementsql.New(tx).CountElementRelations(ctx, elementID)
	return int(n), err
}

// DeleteElementRelations toglie i collegamenti dell'elemento e dice quanti erano.
func DeleteElementRelations(ctx context.Context, tx pgx.Tx, elementID string) (int64, error) {
	return elementsql.New(tx).DeleteElementRelations(ctx, elementID)
}

// MarkElementDeleted segna l'elemento come eliminato; memberID è nil per le azioni di sistema.
func MarkElementDeleted(ctx context.Context, tx pgx.Tx, elementID string, memberID *string) error {
	return elementsql.New(tx).MarkElementDeleted(ctx, elementsql.MarkElementDeletedParams{ElementID: elementID, MemberID: memberID})
}
