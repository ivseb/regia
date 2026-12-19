package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Entità di un oggetto di configurazione: tabella e colonna con cui si ritrovano gli id che
// il registro ha in entity_id (la chiave dell'oggetto sta nel payload, `key` o `entry`).
var objectIDQueries = map[string]string{
	KindProcess:        "select id::text from process_definitions where key = $1 or id::text = $1",
	KindReviewTemplate: "select id::text from questionnaire_templates where key = $1",
	KindReviewType:     "select id::text from review_types where key = $1",
	KindReqCatalog:     "select id::text from requirement_catalogs where key = $1",
}

// ConfigObjectEntityIDs dà gli id con cui il registro conosce l'oggetto (la chiave sola non basta).
func ConfigObjectEntityIDs(ctx context.Context, tx pgx.Tx, kind, key string) ([]string, error) {
	if q, ok := objectIDQueries[kind]; ok {
		rows, err := tx.Query(ctx, q, key)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[string])
	}
	// Politiche di approvazione e organi di governance: la chiave è l'id.
	if (kind == KindApprovalPolicy || kind == KindGovernanceBody) && IsUUID(key) {
		return []string{key}, nil
	}
	return nil, nil
}
