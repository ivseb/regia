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
				where ra.space_id is null and ra.element_id is null and ra.unit_id is null and r.key = 'auditor'
				  and assignment_active(ra.valid_from, ra.expires_at)
				  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, $1))`, memberID).Scan(&has)
	return has, err
}

// NavigationModules elenca i moduli del menu scelti per i gruppi del membro.
func NavigationModules(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select distinct unnest(modules) as k from group_navigation
 where group_id in (select member_groups($1)) order by k`, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// NavigationProfile è il profilo di menu di un gruppo; Revision cambia a ogni modifica.
type NavigationProfile struct {
	Group    string   `json:"group_id"`
	Modules  []string `json:"modules"`
	Revision string   `json:"revision"`
}

// NavigationProfiles elenca i profili di menu dei gruppi.
func NavigationProfiles(ctx context.Context, tx pgx.Tx) ([]NavigationProfile, error) {
	rows, err := tx.Query(ctx, `select group_id::text,modules,revision::text from group_navigation order by group_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[NavigationProfile])
}

// LockNavigationGroup blocca il gruppo (non di sistema) anche alla prima modifica o al ripristino:
// un modulo di modifica vecchio non sovrascrive una scelta più recente né ridà vita a un gruppo cancellato.
func LockNavigationGroup(ctx context.Context, tx pgx.Tx, groupID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select id::text from groups where id=$1 and system_kind is null for update`, groupID).Scan(&id)
	return id, err
}

// NavigationRevision legge la revisione del profilo del gruppo («» se non ne ha uno).
func NavigationRevision(ctx context.Context, tx pgx.Tx, groupID string) (string, error) {
	var rev string
	err := tx.QueryRow(ctx, `select coalesce((select revision::text from group_navigation where group_id=$1),'')`, groupID).Scan(&rev)
	return rev, err
}

// DeleteNavigation toglie il profilo di menu del gruppo.
func DeleteNavigation(ctx context.Context, tx pgx.Tx, groupID string) error {
	_, err := tx.Exec(ctx, `delete from group_navigation where group_id=$1`, groupID)
	return err
}

// SaveNavigation salva il profilo di menu del gruppo e restituisce la nuova revisione.
func SaveNavigation(ctx context.Context, tx pgx.Tx, groupID string, modules []string) (string, error) {
	var rev string
	err := tx.QueryRow(ctx, `insert into group_navigation(group_id,modules) values($1,$2)
 on conflict (tenant_id,group_id) do update set modules=excluded.modules,revision=excluded.revision
 returning revision::text`, groupID, modules).Scan(&rev)
	return rev, err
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
