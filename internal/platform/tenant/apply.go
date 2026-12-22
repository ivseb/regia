package tenant

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/tenant/internal/tenantsql"
)

// Apply esegue fn in una transazione legata al tenant, come Provision: con il ruolo applicativo e
// la RLS, senza password, passando il primo amministratore (per chi deve avere un responsabile).
// Alla fine i nomi di sistema nuovi prendono la lingua del tenant. Serve a «regia tenant apply-model».
func Apply(ctx context.Context, d *db.DB, slug string, fn func(tx pgx.Tx, adminID string) error) error {
	return pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		admin, err := tenantsql.New(tx).TenantAdminBySlug(ctx, slug)
		if err != nil {
			return fmt.Errorf("tenant %q inesistente o senza amministratore", slug)
		}
		if err := bindTenant(ctx, tx, admin.TenantID); err != nil {
			return err
		}
		if err := fn(tx, admin.MemberID); err != nil {
			return err
		}
		lang, err := i18n.TenantLang(ctx, tx)
		if err != nil {
			return err
		}
		return Localize(ctx, tx, lang)
	})
}
