//go:build devtools

package itest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

func TestTenantPartitionsRequireParent(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	e := newTracEnv(t)
	e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta interna"}, 201)
	other := newTracEnv(t)
	other.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta esterna"}, 201)
	if err := d.InTenant(ctx, e.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var own, foreign int
		err := tx.QueryRow(ctx, `select count(*) filter(where tenant_id=app_tenant()),count(*) filter(where tenant_id<>app_tenant()) from activities`).Scan(&own, &foreign)
		if err == nil && (own == 0 || foreign != 0) {
			t.Errorf("attività proprie %d, estranee %d", own, foreign)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err = tx.Exec(ctx, `create table activities_future partition of activities for values from ('2100-01-01') to ('2100-02-01')`); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, `select c.relname from pg_class c where c.relnamespace='public'::regnamespace and c.relispartition and c.relkind in ('r','p')
 and exists(select from pg_attribute where attrelid=c.oid and attname='tenant_id' and not attisdropped)
 and (has_table_privilege('mytrack_app',c.oid,'select, insert, update, delete, truncate, references, trigger')
 or has_any_column_privilege('mytrack_app',c.oid,'select, insert, update, references')) order by c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 0 {
		t.Errorf("partizioni accessibili direttamente: %v", names)
	}
}
