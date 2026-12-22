package tenant

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/tenant/internal/tenantsql"
)

// ensureExternalReviewer crea il ruolo di sistema del revisore esterno: sola lettura su tutta
// l'organizzazione, assegnabile a una persona esterna, con scadenza obbligatoria. Vale solo
// sull'organizzazione, quindi non è mai un ruolo sugli oggetti e non firma. Se c'è già, non si tocca.
func ensureExternalReviewer(ctx context.Context, tx pgx.Tx, lang string) error {
	return tenantsql.New(tx).EnsureExternalReviewerRole(ctx, tenantsql.EnsureExternalReviewerRoleParams{Key: rbac.ExternalReviewerKey,
		Name: i18n.Name(lang, "Revisore esterno"), Permissions: rbac.ReadOnlyPermissions(), ExpiryMaxDays: rbac.ExternalReviewerMaxDays})
}
