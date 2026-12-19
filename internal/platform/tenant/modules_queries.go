package tenant

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StoredModules legge lo stato dei moduli registrato per il tenant (modulo → acceso).
func StoredModules(ctx context.Context, tx pgx.Tx) (map[string]bool, error) {
	rows, err := tx.Query(ctx, "select module, enabled from tenant_modules")
	if err != nil {
		return nil, err
	}
	stored := map[string]bool{}
	var k string
	var on bool
	if _, err := pgx.ForEachRow(rows, []any{&k, &on}, func() error { stored[k] = on; return nil }); err != nil {
		return nil, err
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
	rows, err := tx.Query(ctx, "select module, enabled, updated_at, updated_by from tenant_modules")
	if err != nil {
		return nil, err
	}
	stored := map[string]ModuleRow{}
	for rows.Next() {
		var k string
		var v ModuleRow
		if err := rows.Scan(&k, &v.Enabled, &v.At, &v.By); err != nil {
			rows.Close()
			return nil, err
		}
		stored[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return stored, nil
}

// SetModule accende o spegne un modulo del tenant corrente.
func SetModule(ctx context.Context, tx pgx.Tx, module string, enabled bool, memberID string) error {
	_, err := tx.Exec(ctx, `insert into tenant_modules (tenant_id, module, enabled, updated_by)
				values (app_tenant(), $1, $2, $3)
				on conflict (tenant_id, module) do update set enabled = excluded.enabled,
				  updated_by = excluded.updated_by, updated_at = now()`, module, enabled, memberID)
	return err
}

// HasAuditorRole dice se il membro ha il ruolo di revisore, direttamente o da un gruppo.
func HasAuditorRole(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	var has bool
	err := tx.QueryRow(ctx, `select exists (
				select 1 from role_assignments ra
				join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
				where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.key = 'auditor'
				  and assignment_active(ra.valid_from, ra.expires_at)
				  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, $1))`, memberID).Scan(&has)
	return has, err
}

// AdminRoleID legge l'id del ruolo di amministratore del tenant corrente.
func AdminRoleID(ctx context.Context, tx pgx.Tx) (string, error) {
	var roleID string
	err := tx.QueryRow(ctx, "select id from roles where key = 'tenant_admin'").Scan(&roleID)
	return roleID, err
}

// IsInstanceEmpty dice se l'istanza non ha ancora né organizzazioni né account (query fuori dalle regole di riga).
func IsInstanceEmpty(ctx context.Context, owner *pgxpool.Pool) (bool, error) {
	var empty bool
	err := owner.QueryRow(ctx, "select not exists(select from tenants) and not exists(select from accounts)").Scan(&empty)
	return empty, err
}
