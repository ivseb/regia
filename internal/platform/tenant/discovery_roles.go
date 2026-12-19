package tenant

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// ensureDiscoveryRoles crea i ruoli di sistema che valgono su una Discovery. Se ci sono già, non si toccano.
func ensureDiscoveryRoles(ctx context.Context, tx pgx.Tx, lang string) error {
	for _, r := range rbac.DiscoveryRoles {
		if _, err := tx.Exec(ctx, `insert into roles (tenant_id, key, name, permissions, scopes)
			values (app_tenant(), $1, $2, '{}', '{discovery}')
			on conflict (tenant_id, key) where key is not null do nothing`, r.Key, i18n.Name(lang, r.Name)); err != nil {
			return err
		}
	}
	return nil
}
