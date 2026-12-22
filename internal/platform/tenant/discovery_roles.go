package tenant

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/tenant/internal/tenantsql"
)

// ensureDiscoveryRoles crea i ruoli di sistema che valgono su una Discovery. Se ci sono già, non si toccano.
func ensureDiscoveryRoles(ctx context.Context, tx pgx.Tx, lang string) error {
	q := tenantsql.New(tx)
	for _, r := range rbac.DiscoveryRoles {
		if err := q.EnsureDiscoveryRole(ctx, tenantsql.EnsureDiscoveryRoleParams{Key: r.Key, Name: i18n.Name(lang, r.Name)}); err != nil {
			return err
		}
	}
	return nil
}
