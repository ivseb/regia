package tenant

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// ensureExternalReviewer crea il ruolo di sistema del revisore esterno: sola lettura su tutta
// l'organizzazione, assegnabile a una persona esterna, con scadenza obbligatoria. Vale solo
// sull'organizzazione, quindi non è mai un ruolo sugli oggetti e non firma. Se c'è già, non si tocca.
func ensureExternalReviewer(ctx context.Context, tx pgx.Tx, lang string) error {
	_, err := tx.Exec(ctx, `insert into roles (tenant_id, key, name, permissions, scopes, external_org, expiry_max_days)
		values (app_tenant(), $1, $2, $3, '{org}', true, $4)
		on conflict (tenant_id, key) where key is not null do nothing`,
		rbac.ExternalReviewerKey, i18n.Name(lang, "Revisore esterno"), rbac.ReadOnlyPermissions(), rbac.ExternalReviewerMaxDays)
	return err
}
