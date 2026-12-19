//go:build devtools

package itest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/platform/db"
)

// La base sostituisce le migrazioni accorpate: si esegue su un database nuovo, si
// segna soltanto su uno che le ha già tutte, e ferma chi ne ha solo una parte.
func TestMigrationsBaseline(t *testing.T) {
	ctx := context.Background()
	m1 := "create table a (id int);"
	m2 := "create table b (id int);"
	old := fstest.MapFS{"0001_a.sql": {Data: []byte(m1)}, "0002_b.sql": {Data: []byte(m2)}}
	sq := func(v, body string) string {
		s := sha256.Sum256([]byte(body))
		return v + " " + hex.EncodeToString(s[:]) + "\n"
	}
	squashed := fstest.MapFS{
		"0000_baseline.sql": {Data: []byte(db.Baseline + "\n" + m1 + "\n" + m2)},
		db.SquashedFile:     {Data: []byte(sq("0001_a", m1) + sq("0002_b", m2))},
		"0003_c.sql":        {Data: []byte("create table c (id int);")},
	}
	versions := func(p *pgxpool.Pool) string {
		var s string
		if err := p.QueryRow(ctx, "select string_agg(version, ',' order by version) from schema_migrations").Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	const all = "0000_baseline,0001_a,0002_b,0003_c"

	t.Run("database esistente", func(t *testing.T) {
		p := scratchPool(t, scratchDB(t, "base_old"))
		if _, err := db.Migrate(ctx, p, old, quietLog); err != nil {
			t.Fatal(err)
		}
		n, err := db.Migrate(ctx, p, squashed, quietLog)
		if err != nil || n != 1 {
			t.Fatalf("dopo l'accorpamento: %d %v", n, err)
		}
		if v := versions(p); v != all {
			t.Fatalf("versioni: %s", v)
		}
		if n, err := db.Migrate(ctx, p, squashed, quietLog); err != nil || n != 0 {
			t.Fatalf("seconda esecuzione: %d %v", n, err)
		}
	})
	t.Run("database nuovo", func(t *testing.T) {
		p := scratchPool(t, scratchDB(t, "base_new"))
		n, err := db.Migrate(ctx, p, squashed, quietLog)
		if err != nil || n != 2 {
			t.Fatalf("primo avvio: %d %v", n, err)
		}
		if v := versions(p); v != all {
			t.Fatalf("versioni: %s", v)
		}
		if _, err := p.Exec(ctx, "insert into a values (1); insert into b values (1); insert into c values (1)"); err != nil {
			t.Fatal(err)
		}
	})
	// Un secondo accorpamento riscrive la base e vi accorpa anche 0003_c: chi l'aveva già
	// segnata e ha 0003_c aggiorna solo il checksum; chi è fermo prima di 0003_c si ferma.
	m3 := "create table c (id int);"
	again := fstest.MapFS{
		"0000_baseline.sql": {Data: []byte(db.Baseline + "\n" + m1 + "\n" + m2 + "\n" + m3)},
		db.SquashedFile:     {Data: []byte(sq("0001_a", m1) + sq("0002_b", m2) + sq("0003_c", m3))},
		"0004_d.sql":        {Data: []byte("create table d (id int);")},
	}
	t.Run("base accorpata di nuovo", func(t *testing.T) {
		p := scratchPool(t, scratchDB(t, "base_again"))
		if _, err := db.Migrate(ctx, p, squashed, quietLog); err != nil {
			t.Fatal(err)
		}
		// Il controllo prima dell'installazione la vede da aggiornare, non modificata.
		if st, err := db.Status(ctx, p, again); err != nil || len(st.Modified) != 0 || !slices.Contains(st.Pending, "0000_baseline") {
			t.Fatalf("stato prima del secondo accorpamento: %+v %v", st, err)
		}
		n, err := db.Migrate(ctx, p, again, quietLog)
		if err != nil || n != 1 {
			t.Fatalf("dopo il secondo accorpamento: %d %v", n, err)
		}
		if v := versions(p); v != all+",0004_d" {
			t.Fatalf("versioni: %s", v)
		}
		if n, err := db.Migrate(ctx, p, again, quietLog); err != nil || n != 0 {
			t.Fatalf("seconda esecuzione: %d %v", n, err)
		}
		behind := scratchPool(t, scratchDB(t, "base_again_behind"))
		first := fstest.MapFS{"0000_baseline.sql": squashed["0000_baseline.sql"], db.SquashedFile: squashed[db.SquashedFile]}
		if _, err := db.Migrate(ctx, behind, first, quietLog); err != nil {
			t.Fatal(err)
		}
		if st, err := db.Status(ctx, behind, again); err != nil || !slices.Contains(st.Modified, "0000_baseline") {
			t.Fatalf("stato di chi è indietro: %+v %v", st, err)
		}
		if _, err := db.Migrate(ctx, behind, again, quietLog); err == nil || !strings.Contains(err.Error(), "0003_c") {
			t.Fatalf("serviva un errore che indica la versione da installare prima: %v", err)
		}
	})
	t.Run("database a metà", func(t *testing.T) {
		p := scratchPool(t, scratchDB(t, "base_half"))
		if _, err := db.Migrate(ctx, p, fstest.MapFS{"0001_a.sql": {Data: []byte(m1)}}, quietLog); err != nil {
			t.Fatal(err)
		}
		_, err := db.Migrate(ctx, p, squashed, quietLog)
		if err == nil || !strings.Contains(err.Error(), "0002_b") {
			t.Fatalf("serviva un errore che indica la versione da installare prima: %v", err)
		}
	})
}
