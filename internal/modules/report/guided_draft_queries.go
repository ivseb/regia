package report

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// MarkGuidedDraftPublished collega la bozza guidata dell'autore alla richiesta pubblicata e la stacca dal portale:
// il testo finale può differire dalla proposta, la guida conserva la versione condivisa senza esporre campi o
// modifiche riservate del portale.
func MarkGuidedDraftPublished(ctx context.Context, tx pgx.Tx, publishedID, portalID, ownerID string) error {
	_, err := tx.Exec(ctx, `update guided_drafts set published_id=$1,portal_id=null,
    revision=revision+1,updated_at=now() where portal_id=$2 and owner_id=$3`, publishedID, portalID, ownerID)
	return err
}

// Choice è un elemento di un elenco di scelta, per chiave e nome.
type Choice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ReviewTypeChoices elenca i tipi di valutazione non archiviati, per nome.
func ReviewTypeChoices(ctx context.Context, tx pgx.Tx) ([]Choice, error) {
	rows, err := tx.Query(ctx, `select key, name from review_types where not archived order by name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Choice])
}

// FieldChoices elenca i campi ammessi nelle misure (enumerati, stato, testo e booleani non multipli), per nome.
func FieldChoices(ctx context.Context, tx pgx.Tx) ([]Choice, error) {
	rows, err := tx.Query(ctx, `select key, name from field_defs where data_type in ('enum','state','string','boolean') and not is_multi order by name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Choice])
}
