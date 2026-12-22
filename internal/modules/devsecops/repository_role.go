package devsecops

import (
	"context"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/platform/i18n"
)

// Un invio diretto può non indicare il repository. Il nome del servizio
// identifica comunque il vincolo imposto dall'associazione confermata.
func serviceRole(ctx context.Context, tx pgx.Tx, name string) (contract.RepositoryRole, error) {
	role, err := deploysql.New(tx).ConfirmedRepositoryRole(ctx, name)
	if err == pgx.ErrNoRows {
		return contract.ApplicationCode, nil
	}
	return contract.RepositoryRole(role), err
}

func unsupportedVersion(ctx context.Context) error {
	const code = "validation.devsecops.repository_version"
	return engine.InvalidCode(code, "service", "%s", i18n.T(i18n.Lang(ctx), code))
}

func validatePublication(ctx context.Context, tx pgx.Tx, name string, r contract.Release, manual bool) (bool, error) {
	role, err := serviceRole(ctx, tx, name)
	if err != nil || role.Application() {
		return true, err
	}
	if !role.Versions() || manual || r.Environment != "" || r.ChangeNumber != "" || len(r.ChangeAliases) > 0 ||
		r.PlannedFor != nil || r.IncludedKeys != nil || (r.State != "" && r.State != "published") {
		return false, unsupportedVersion(ctx)
	}
	return false, nil
}
