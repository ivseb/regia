package search

import (
	"errors"
	"strings"
	"testing"

	"regia/internal/engine/element"
)

// Forme della condizione «col è tra gli elementi della sottoquery» (inSQL): elenco di id,
// sottoquery annidata come join solo al primo livello di una risoluzione in id, altrimenti
// exists riga per riga; le colonne di «e» passano da un alias perché la sottoquery ridefinisce «e».
func TestInSQLNestedSubquery(t *testing.T) {
	sub := subSQL(func(*element.Sqlb) string { return "e.type_id = 'x'" })
	contains := func(t *testing.T, s, part string) {
		t.Helper()
		if !strings.Contains(s, part) {
			t.Errorf("%q non contiene %q", s, part)
		}
	}
	sb := &element.Sqlb{}
	if got := inSQL(sb, "r.target_id", []string{"a", "b"}, nil); got != "r.target_id = any($1::uuid[])" || sb.Nested {
		t.Errorf("elenco: %q (annidata %v)", got, sb.Nested)
	}
	if got := inSQL(&element.Sqlb{}, "r.target_id", nil, nil); got != "r.target_id = any($1::uuid[])" {
		t.Errorf("elenco vuoto: %q", got)
	}
	sb = &element.Sqlb{}
	got := inSQL(sb, "r.target_id", nil, []subSQL{sub})
	contains(t, got, "exists (select 1")
	contains(t, got, "where e.id = r.target_id and e.type_id = 'x' offset 0)")
	if !sb.Nested || len(sb.ExecArgs()) != 1 {
		t.Error("la query con la sottoquery annidata va eseguita con il piano per i valori veri")
	}
	got = inSQL(&element.Sqlb{}, "e.parent_id", nil, []subSQL{sub})
	contains(t, got, "from (select e.parent_id) ref(id)")
	contains(t, got, "e.id = ref.id")
	got = inSQL(&element.Sqlb{Set: true}, "e.parent_id", nil, []subSQL{sub})
	if !strings.HasPrefix(got, "e.parent_id in (select e.id") {
		t.Errorf("risoluzione in id: %q", got)
	}
	// Con un elenco o dentro row() torna il predicato riga per riga.
	got = inSQL(&element.Sqlb{Set: true}, "e.parent_id", []string{"a"}, []subSQL{sub})
	contains(t, got, "e.parent_id = $1::uuid or exists")
	sb = &element.Sqlb{Set: true}
	got = sb.Row(func() string { return inSQL(sb, "v.v_ref", nil, []subSQL{sub}) })
	contains(t, got, "where e.id = v.v_ref and")
	if !sb.Set {
		t.Error("row deve ripristinare set")
	}
}

// Sintassi delle sottoquery e delle relazioni (query_rel.go).
func TestParseSottoquery(t *testing.T) {
	src := `tipo: application collegata: (tipo: risk fase: aperta "registro (fornitori)"), DEM-3 (nota)`
	q, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Clauses) != 2 || q.Clauses[1].Name != "collegata" {
		t.Fatalf("clausole: %+v", q.Clauses)
	}
	vs := q.Clauses[1].Values
	if len(vs) != 2 || vs[0].Op != "sub" || vs[1].Op != "eq" || vs[1].A != "DEM-3" {
		t.Fatalf("valori: %+v", vs)
	}
	sub := vs[0].Sub
	if sub == nil || len(sub.Clauses) != 2 || sub.Clauses[0].Name != "tipo" || len(sub.Text) != 1 || sub.Text[0].Text != "registro (fornitori)" {
		t.Fatalf("sottoquery: %+v", sub)
	}
	// Le posizioni sono quelle della query intera.
	if got := src[sub.Clauses[1].NamePos:sub.Clauses[1].NameEnd]; got != "fase" {
		t.Errorf("posizione nella sottoquery: %q", got)
	}
	// Fuori da una clausola le parentesi restano testo libero.
	if len(q.Text) != 1 || q.Text[0].Text != "(nota)" {
		t.Errorf("testo libero: %+v", q.Text)
	}
	// Sottoquery annidata.
	q, err = Parse(`genitore: (tipo: epic collegata: (tipo: application))`)
	if err != nil || q.Clauses[0].Values[0].Sub.Clauses[1].Values[0].Sub == nil {
		t.Fatalf("annidata: %v %+v", err, q)
	}
	for _, bad := range []struct{ src, frag string }{
		{`collegata: (tipo: risk`, "(tipo: risk"},
		{`collegata: ()`, "()"},
		{`collegata: (tipo: risk ordina per: fase)`, "fase"},
		{`a: (b: (c: (d: (e: x))))`, "(d: (e: x))"},
	} {
		_, err := Parse(bad.src)
		var qe *QueryError
		if !errors.As(err, &qe) {
			t.Errorf("%s: atteso un errore, ottenuto %v", bad.src, err)
			continue
		}
		if got := bad.src[qe.Pos:qe.End]; got != bad.frag {
			t.Errorf("%s: frammento %q, atteso %q (%s)", bad.src, got, bad.frag, qe.Msg)
		}
	}
	// In modalità tollerante (autocompletamento) la parentesi aperta arriva a fine testo.
	q, err = parseQuery(`tipo: application collegata: (tipo: ri`, true)
	if q == nil || len(q.Clauses) != 2 || q.Clauses[1].Values[0].Sub == nil {
		t.Fatalf("tollerante: %v %+v", err, q)
	}
}
