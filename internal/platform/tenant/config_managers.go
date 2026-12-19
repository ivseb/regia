package tenant

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// ensureConfigManagerRoles crea i ruoli «Gestore …»: uno per area, sull'organizzazione, e uno per gli oggetti
// delle aree che ne hanno, senza permessi. Chi li tiene gestisce la configurazione dell'area o dell'oggetto.
func ensureConfigManagerRoles(ctx context.Context, tx pgx.Tx, lang string) error {
	for _, r := range rbac.ConfigManagerRoles {
		if _, err := tx.Exec(ctx, `insert into roles (tenant_id, key, name, permissions, scopes, config_area)
			values (app_tenant(), $1, $2, $3, '{org}', $4) on conflict (tenant_id, key) where key is not null do nothing`,
			r.Key, i18n.Name(lang, r.Name), append([]string{}, r.Permissions...), r.Area); err != nil {
			return err
		}
		if r.ObjectKey == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `insert into roles (tenant_id, key, name, permissions, scopes, config_area)
			values (app_tenant(), $1, $2, '{}', '{config}', $3) on conflict (tenant_id, key) where key is not null do nothing`,
			r.ObjectKey, i18n.Name(lang, r.ObjectName), r.Area); err != nil {
			return err
		}
	}
	return nil
}
