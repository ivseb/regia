package tenant

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/platform/tenant/internal/tenantsql"
)

// StoredModules legge lo stato dei moduli registrato per il tenant (modulo → acceso).
func StoredModules(ctx context.Context, tx pgx.Tx) (map[string]bool, error) {
	rows, err := tenantsql.New(tx).TenantModules(ctx)
	if err != nil {
		return nil, err
	}
	stored := make(map[string]bool, len(rows))
	for _, r := range rows {
		stored[r.Module] = r.Enabled
	}
	return stored, nil
}

// ModuleRow è lo stato registrato di un modulo, con chi e quando l'ha cambiato.
type ModuleRow struct {
	Enabled bool
	At      time.Time
	By      *string
}

// ModuleRows legge lo stato dei moduli registrato per il tenant, con chi e quando l'ha cambiato.
func ModuleRows(ctx context.Context, tx pgx.Tx) (map[string]ModuleRow, error) {
	rows, err := tenantsql.New(tx).TenantModuleRows(ctx)
	if err != nil {
		return nil, err
	}
	stored := make(map[string]ModuleRow, len(rows))
	for _, r := range rows {
		stored[r.Module] = ModuleRow{Enabled: r.Enabled, At: r.UpdatedAt, By: r.UpdatedBy}
	}
	return stored, nil
}

// SetModule accende o spegne un modulo del tenant corrente.
func SetModule(ctx context.Context, tx pgx.Tx, module string, enabled bool, memberID string) error {
	return tenantsql.New(tx).UpsertTenantModule(ctx, tenantsql.UpsertTenantModuleParams{Module: module, Enabled: enabled, MemberID: memberID})
}

// HasAuditorRole dice se il membro ha il ruolo di revisore, direttamente o da un gruppo.
func HasAuditorRole(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	return tenantsql.New(tx).HasAuditorRole(ctx, memberID)
}

// AdminRoleID legge l'id del ruolo di amministratore del tenant corrente.
func AdminRoleID(ctx context.Context, tx pgx.Tx) (string, error) {
	return tenantsql.New(tx).AdminRoleID(ctx)
}

// IsInstanceEmpty dice se l'istanza non ha ancora né organizzazioni né account (query fuori dalle regole di riga).
func IsInstanceEmpty(ctx context.Context, owner *pgxpool.Pool) (bool, error) {
	return tenantsql.New(owner).InstanceEmpty(ctx)
}
