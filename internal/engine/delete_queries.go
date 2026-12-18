package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// DeletionBlocker è un motivo per cui l'elemento non si elimina, con quante righe lo trattengono.
type DeletionBlocker struct {
	Code  string `json:"code"`
	Count int    `json:"count"`
}

// deletionBlockers: una query per motivo; $1 è l'elemento.
var deletionBlockers = []struct{ code, sql string }{
	{"children", `select count(*) from elements where parent_id = $1 and deleted_at is null`},
	{"comments", `select count(*) from comments where element_id = $1 and deleted_at is null`},
	{"attachments", `select count(*) from attachments where element_id = $1`},
	{"approvals", `select count(*) from approval_requests where element_id = $1`},
	{"work_logs", `select count(*) from work_logs where element_id = $1`},
	{"evidence", `select count(*) from grc_evidence_controls where control_element_id = $1`},
	{"deployments", `select count(*) from deployments where application_element_id = $1`},
}

// ElementHistoryBlockers conta, per motivo, ciò che dà all'elemento una storia (figli, commenti, allegati,
// approvazioni, ore, evidenze, rilasci); restano solo i motivi con almeno una riga.
func ElementHistoryBlockers(ctx context.Context, tx pgx.Tx, elementID string) ([]DeletionBlocker, error) {
	out := []DeletionBlocker{}
	for _, b := range deletionBlockers {
		var n int
		if err := tx.QueryRow(ctx, b.sql, elementID).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			out = append(out, DeletionBlocker{Code: b.code, Count: n})
		}
	}
	return out, nil
}

// CountElementRelations conta i collegamenti dell'elemento, in entrata e in uscita.
func CountElementRelations(ctx context.Context, tx pgx.Tx, elementID string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `select count(*) from relations where source_id = $1 or target_id = $1`, elementID).Scan(&n)
	return n, err
}

// DeleteElementRelations toglie i collegamenti dell'elemento e dice quanti erano.
func DeleteElementRelations(ctx context.Context, tx pgx.Tx, elementID string) (int64, error) {
	tag, err := tx.Exec(ctx, `delete from relations where source_id = $1 or target_id = $1`, elementID)
	return tag.RowsAffected(), err
}

// MarkElementDeleted segna l'elemento come eliminato; memberID è nil per le azioni di sistema.
func MarkElementDeleted(ctx context.Context, tx pgx.Tx, elementID string, memberID any) error {
	_, err := tx.Exec(ctx, `update elements set deleted_at = now(), version = version + 1, updated_by = $2::uuid
			where id = $1 and deleted_at is null`, elementID, memberID)
	return err
}
