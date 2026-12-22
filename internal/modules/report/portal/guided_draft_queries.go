package portal

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/report/internal/reportsql"
)

// MarkGuidedDraftPublished collega la bozza guidata dell'autore alla richiesta pubblicata e la stacca dal portale:
// il testo finale può differire dalla proposta, la guida conserva la versione condivisa senza esporre campi o
// modifiche riservate del portale.
func MarkGuidedDraftPublished(ctx context.Context, tx pgx.Tx, publishedID, portalID, ownerID string) error {
	return reportsql.New(tx).MarkGuidedDraftPublished(ctx, reportsql.MarkGuidedDraftPublishedParams{
		PublishedID: publishedID, PortalID: portalID, OwnerID: ownerID})
}

// Choice è un elemento di un elenco di scelta, per chiave e nome.
type Choice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ReviewTypeChoices elenca i tipi di valutazione non archiviati, per nome.
func ReviewTypeChoices(ctx context.Context, tx pgx.Tx) ([]Choice, error) {
	rows, err := reportsql.New(tx).ReviewTypeChoices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Choice, len(rows))
	for i, r := range rows {
		out[i] = Choice(r)
	}
	return out, nil
}

// FieldChoices elenca i campi ammessi nelle misure (enumerati, stato, testo e booleani non multipli), per nome.
func FieldChoices(ctx context.Context, tx pgx.Tx) ([]Choice, error) {
	rows, err := reportsql.New(tx).FieldChoices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Choice, len(rows))
	for i, r := range rows {
		out[i] = Choice(r)
	}
	return out, nil
}
