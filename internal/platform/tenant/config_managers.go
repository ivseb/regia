package tenant

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/tenant/internal/tenantsql"
)

// ensureConfigManagerRoles crea i ruoli «Gestore …»: uno per area, sull'organizzazione, e uno per gli oggetti
// delle aree che ne hanno, senza permessi. Chi li tiene gestisce la configurazione dell'area o dell'oggetto.
func ensureConfigManagerRoles(ctx context.Context, tx pgx.Tx, lang string) error {
	q := tenantsql.New(tx)
	for _, r := range rbac.ConfigManagerRoles {
		if err := q.EnsureConfigManagerRole(ctx, tenantsql.EnsureConfigManagerRoleParams{Key: r.Key, Name: i18n.Name(lang, r.Name),
			Permissions: append([]string{}, r.Permissions...), Area: r.Area}); err != nil {
			return err
		}
		if r.ObjectKey == "" {
			continue
		}
		if err := q.EnsureConfigObjectRole(ctx, tenantsql.EnsureConfigObjectRoleParams{Key: r.ObjectKey, Name: i18n.Name(lang, r.ObjectName), Area: r.Area}); err != nil {
			return err
		}
	}
	return nil
}
