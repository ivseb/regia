package db

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSplitStatements(t *testing.T) {
	sql := `-- regia:no-transaction
-- Indici senza blocco.
create index concurrently if not exists a_idx on t (x);
/* commento; con punto e virgola */
insert into t values ('a;b', 'it''s; ok', "col;umn");
do $$ begin perform 1; end $$;
select $tag$ testo; $$ annidato $tag$;
-- solo un commento;
select 1`
	got, err := SplitStatements(sql)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-- regia:no-transaction\n-- Indici senza blocco.\ncreate index concurrently if not exists a_idx on t (x)",
		"/* commento; con punto e virgola */\ninsert into t values ('a;b', 'it''s; ok', \"col;umn\")",
		"do $$ begin perform 1; end $$",
		"select $tag$ testo; $$ annidato $tag$",
		"-- solo un commento;\nselect 1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("istruzioni:\n%q\nattese:\n%q", got, want)
	}
	for _, bad := range []string{"select 'aperta", "select $$ aperto", "/* aperto"} {
		if _, err := SplitStatements(bad); err == nil {
			t.Errorf("%q: atteso un errore", bad)
		}
	}
}

func TestNoTxDirective(t *testing.T) {
	cases := map[string]bool{
		"-- regia:no-transaction\ncreate index concurrently x on t (a);":                     true,
		"-- Indici grandi\n\n-- regia:no-transaction\ncreate index concurrently x on t (a);": true,
		"create table t (a int);\n-- regia:no-transaction":                                   false, // solo in testa
		"-- regia:no-transactions\nselect 1":                                                 false,
		"select 1":                                                                           false,
	}
	for body, want := range cases {
		if got := hasDirective([]byte(body), NoTransaction); got != want {
			t.Errorf("%q: %v, atteso %v", body, got, want)
		}
	}
	m := concurrentIndex.FindStringSubmatch(stripLeadingComments("-- c\ncreate unique index concurrently if not exists \"elements_x\" on elements (a)"))
	if m == nil || m[1] == "" || m[2] != `"elements_x"` || m[3] != "elements" || m[4] != "(a)" {
		t.Fatalf("nome dell'indice: %v", m)
	}
}

func TestChildIndexName(t *testing.T) {
	if n := childIndexName("public.activities_2026_11", "activities_x_idx"); n != "activities_x_idx_activities_2026_11" {
		t.Fatal(n)
	}
	long := childIndexName("activities_partizione_con_un_nome_molto_lungo", "indice_con_un_nome_anche_lui_lungo")
	if len(long) > 63 {
		t.Fatalf("%s: %d byte", long, len(long))
	}
}

func TestReadMigrationsWithSquashed(t *testing.T) {
	sum := sha256.Sum256([]byte("create table a ();"))
	fsys := fstest.MapFS{
		"0000_baseline.sql": {Data: []byte(Baseline + "\ncreate table a ();")},
		"0003_c.sql":        {Data: []byte("create table c ();")},
		SquashedFile:        {Data: []byte("# accorpate\n0001_a " + hex.EncodeToString(sum[:]) + "\n")},
	}
	files, err := readMigrations(fsys)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range files {
		got = append(got, fmt.Sprintf("%s base=%v accorpata=%v", m.version, m.baseline, m.squashed))
	}
	want := []string{"0000_baseline base=true accorpata=false", "0001_a base=false accorpata=true", "0003_c base=false accorpata=false"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("migrazioni lette: %v", got)
	}
	if files[1].sum != sum {
		t.Fatal("checksum dell'accorpata non letto")
	}
	if _, err := readMigrations(fstest.MapFS{SquashedFile: {Data: []byte("0001_a nonhex\n")}}); err == nil {
		t.Fatal("una riga sbagliata dell'elenco deve dare errore")
	}
}
