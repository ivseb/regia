package tenant

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

// Apply esegue fn in una transazione legata al tenant, come Provision: con il ruolo applicativo e
// la RLS, senza password, passando il primo amministratore (per chi deve avere un responsabile).
// Alla fine i nomi di sistema nuovi prendono la lingua del tenant. Serve a «regia tenant apply-model».
func Apply(ctx context.Context, d *db.DB, slug string, fn func(tx pgx.Tx, adminID string) error) error {
	return pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		var tenantID, adminID string
		err := tx.QueryRow(ctx, `select t.id, ra.member_id from tenants t
			join roles r on r.tenant_id = t.id and r.key = 'tenant_admin'
			join role_assignments ra on ra.tenant_id = t.id and ra.role_id = r.id and ra.member_id is not null
			and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
			where t.slug = $1 order by ra.created_at limit 1`, slug).Scan(&tenantID, &adminID)
		if err != nil {
			return fmt.Errorf("tenant %q inesistente o senza amministratore", slug)
		}
		if err := bindTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		if err := fn(tx, adminID); err != nil {
			return err
		}
		lang, err := i18n.TenantLang(ctx, tx)
		if err != nil {
			return err
		}
		return Localize(ctx, tx, lang)
	})
}
