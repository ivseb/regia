//go:build devtools

package itest

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/embeddedpg"
	"regia/migrations"
)

func TestReleaseUpgrade(t *testing.T) {
	dir := os.Getenv("REGIA_TEST_SCHEMAS")
	if dir == "" {
		t.Skip("gli schemi storici sono preparati da scripts/test-upgrade.sh")
	}
	ctx := t.Context()
	d := needDB(t)
	// Il processo di prova parte da un cluster vuoto e vi applica lo schema corrente.
	verifyUpgrade(t, d, "database vuoto")
	pg, err := embeddedpg.New(t.TempDir(), os.Getenv("REGIA_PG_BIN"), quietLog)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := pg.Stop(10 * time.Second); err != nil {
			t.Error(err)
		}
	}()
	old, err := db.Open(ctx, pg.OwnerURL(), pg.AppURL())
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	apply := func(files fs.FS) {
		n, err := db.Migrate(ctx, old.Owner, files, quietLog)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("Migrazioni eseguite nel passaggio: %d", n)
	}
	apply(os.DirFS(filepath.Join(dir, "release", "migrations")))
	var tenantID, memberID string
	err = old.Owner.QueryRow(ctx, `with org as (
 insert into tenants(slug,name) values ($1,$2) returning id
 ) insert into members(tenant_id,display_name) select id,$3 from org returning tenant_id::text,id::text`,
		"upgrade", "Organizzazione di prova", "Membro di prova").Scan(&tenantID, &memberID)
	if err != nil {
		t.Fatal(err)
	}
	bridges, err := filepath.Glob(filepath.Join(dir, "bridge-*", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bridge := range bridges {
		apply(os.DirFS(bridge))
	}
	apply(migrations.FS)
	verifyUpgrade(t, old, "ultima versione rilasciata")
	var name string
	err = old.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "select display_name from members where id=$1", memberID).Scan(&name)
	})
	if err != nil || name != "Membro di prova" {
		t.Fatalf("lettura dei dati dopo l'aggiornamento: %q, %v", name, err)
	}
	t.Log("Membro leggibile con il ruolo applicativo dopo l'aggiornamento")
}

func verifyUpgrade(t *testing.T, d *db.DB, from string) {
	t.Helper()
	st, err := db.Status(t.Context(), d.Owner, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Applied) == 0 || len(st.Pending)+len(st.Unknown)+len(st.Modified) != 0 {
		t.Fatalf("%s: schema incompleto o modificato", from)
	}
	n, err := db.Migrate(t.Context(), d.Owner, migrations.FS, quietLog)
	if err != nil || n != 0 {
		t.Fatalf("%s: secondo giro del migratore: %d, %v", from, n, err)
	}
	t.Logf("Da %s: %d versioni applicate, 0 al secondo giro", from, len(st.Applied))
}
