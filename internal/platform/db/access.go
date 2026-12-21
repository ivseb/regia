package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
)

// CheckApplicationAccess va eseguita sul pool applicativo dopo le migrazioni.
// Gli accessi effettivi comprendono i privilegi di PUBLIC e dei ruoli ereditati.
// row_security_active rileva anche il proprietario che aggira le politiche.
func CheckApplicationAccess(ctx context.Context, app interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) error {
	var unsafeRole, child, noRLS bool
	err := app.QueryRow(ctx, `
		with accessible as (
			select c.oid, c.relispartition
			from pg_catalog.pg_class c
			where c.relnamespace = 'public'::regnamespace and c.relkind in ('r', 'p', 'f')
			and (c.relispartition or exists (
				select 1 from pg_catalog.pg_attribute a
				where a.attrelid=c.oid and a.attname='tenant_id' and not a.attisdropped))
			and (has_table_privilege(c.oid, 'select, insert, update, delete, truncate, references, trigger')
				or has_any_column_privilege(c.oid, 'select, insert, update, references')
				or case when current_setting('server_version_num')::int >= 170000
					then has_table_privilege(c.oid, 'maintain') else false end)
		)
		select rolsuper or rolbypassrls,
			exists(select 1 from accessible where relispartition),
			exists(select 1 from accessible where not relispartition and not row_security_active(oid))
		from pg_catalog.pg_roles where rolname=current_user`).Scan(&unsafeRole, &child, &noRLS)
	switch {
	case err != nil:
		// Un errore di connessione può contenere l'URL del database.
		return errors.New(i18n.T("it", "database.access.unavailable"))
	case unsafeRole:
		return errors.New(i18n.T("it", "database.access.role"))
	case child:
		return errors.New(i18n.T("it", "database.access.partition"))
	case noRLS:
		return errors.New(i18n.T("it", "database.access.rls"))
	default:
		return nil
	}
}
