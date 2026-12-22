package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
)

// HasAccess dice se il membro ha a che fare con le scoperte (le crea, ne è titolare o ha un incarico su una di esse);
// chi amministra ci ha sempre a che fare.
func HasAccess(ctx context.Context, tx pgx.Tx, memberID string, admin bool) (bool, error) {
	return discoverysql.New(tx).HasAccess(ctx, discoverysql.HasAccessParams{Member: memberID, Admin: admin})
}
