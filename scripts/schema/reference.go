package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

// La documentazione deve riflettere il risultato di tutte le migrazioni, anche
// quando una tabella o una chiave ha cambiato nome. Non si leggono righe utente.
func writeReference(ctx context.Context, pool *pgxpool.Pool, file string) error {
	const query = `
		select jsonb_object_agg(c.relname, jsonb_build_object(
			'rls', c.relrowsecurity, 'forced', c.relforcerowsecurity,
			'policies', array(select polname from pg_policy where polrelid=c.oid order by polname),
			'constraints', array(select pg_get_constraintdef(oid) from pg_constraint
				where conrelid=c.oid order by conname),
			'links', array(select distinct confrelid::regclass::text from pg_constraint
				where conrelid=c.oid and contype='f' order by 1),
			'indexes', array(select pg_get_indexdef(indexrelid) from pg_index
				where indrelid=c.oid order by 1)
		))::text
		from pg_class c
		where c.relnamespace='public'::regnamespace and c.relkind in ('r','p')
			and c.relname <> 'schema_migrations'`
	var data string
	if err := pool.QueryRow(ctx, query).Scan(&data); err != nil {
		return fmt.Errorf("catalogo dei vincoli: %w", err)
	}
	return os.WriteFile(file, []byte(data+"\n"), 0o600)
}
