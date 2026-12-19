package access

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/identityrules"
)

// lapseAssignments revoca gli incarichi manuali che nessuno ha confermato dopo lo spostamento
// della persona in un'altra unità.
func (s *Service) lapseAssignments(ctx context.Context, tx pgx.Tx) (int, error) {
	return identityrules.Lapse(ctx, tx)
}
