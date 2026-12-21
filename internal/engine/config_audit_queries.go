package engine

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/controlsql"
)

// ConfigObjectEntityIDs dà gli id con cui il registro conosce l'oggetto (la chiave sola non basta).
// Il registro tiene in entity_id l'id della tabella di ogni tipo di oggetto; la chiave sta nel payload.
func ConfigObjectEntityIDs(ctx context.Context, tx pgx.Tx, kind, key string) ([]string, error) {
	q := controlsql.New(tx)
	switch kind {
	case KindProcess:
		return q.ProcessEntityIDs(ctx, key)
	case KindReviewTemplate:
		return q.ReviewTemplateEntityIDs(ctx, key)
	case KindReviewType:
		return q.ReviewTypeEntityIDs(ctx, key)
	case KindReqCatalog:
		return q.RequirementCatalogEntityIDs(ctx, key)
	}
	// Politiche di approvazione e organi di governance: la chiave è l'id.
	if (kind == KindApprovalPolicy || kind == KindGovernanceBody) && IsUUID(key) {
		return []string{key}, nil
	}
	return nil, nil
}
