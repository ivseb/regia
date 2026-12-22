package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestStructure(t *testing.T) {
	r := &report{Packages: map[string]size{}, Limits: limits{}}
	const pkg = "internal/modules/a"
	const source = `package a
 import (
  alias "regia/internal/modules/b/child"
  "regia/internal/modules/a/child"
  "regia/internal/engine"
  "regia/internal/\x61pi"
 )
 // Due simboli diversi dell'altra area, uno usato due volte. I tipi non contano.
 var _, _, _ = alias.One, alias.One, alias.Two
 var _ []*alias.Kind = make([]*alias.Kind, 0)
 var _ = alias.Shape{}
 // Sample raggruppa i dati.
 type Sample[T any] struct{ V map [string] any }
 // Il gruppo riguarda la stessa unità.
 const ( One = 1; Two = 2 )
 var Visible string
 type Missing int
 func (s *Sample[T]) step(in map[string]any) map[string]any { return in }
 func (s *Sample[T]) Run(){
  // map[string]any
  _ = "map[string]any"
  tx.Exec(ctx, q) //nolint:errcheck,unconvert
 }
`
	if err := r.inspect(pkg+"/a.go", []byte(source)); err != nil {
		t.Fatal(err)
	}
	if err := r.inspect(pkg+"/a_test.go", []byte(source)); err != nil {
		t.Fatal(err)
	}
	want := limits{
		"maps":             {pkg: 1},
		"sql":              {pkg: 1},
		"areaDependencies": {"a -> b": 1},
		"moduleImports":    {pkg + " -> internal/modules/b/child": 3},
		"reverseImports":   {pkg + "/a.go -> internal/api": 1, pkg + "/a_test.go -> internal/api": 1},
		"undocumented":     {pkg + ".Sample.Run": 1, pkg + ".Visible": 1, pkg + ".Missing": 1},
		"nolint":           {pkg + "/a.go:errcheck": 1, pkg + "/a.go:unconvert": 1, pkg + "/a_test.go:errcheck": 1, pkg + "/a_test.go:unconvert": 1},
	}
	if !reflect.DeepEqual(r.Limits, want) || r.Packages[pkg].Files != 1 {
		t.Fatalf("misure inattese: %+v", r)
	}
}

func TestLengths(t *testing.T) {
	r := &report{Packages: map[string]size{}, Limits: limits{}}
	for _, tc := range []struct {
		name string
		n    int
	}{{"limit", 80}, {"over", 81}, {"large", 201}} {
		text := "package a\nfunc " + tc.name + "() {\n// spiegazione\n" + strings.Repeat("action()\n", tc.n) + "}\n"
		text += strings.Repeat("\n", 600-strings.Count(text, "\n"))
		if tc.name == "large" {
			text += "\n"
		}
		if err := r.inspect("cmd/a/"+tc.name+".go", []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if r.Functions != 3 || r.PhysicalOver80 != 3 || r.Over200 != 1 || r.PhysicalOver200 != 1 {
		t.Fatal(r)
	}
	if len(r.Limits["longFunctions"]) != 2 || r.Limits["longFunctions"]["cmd/a/over.go:over"] != 81 ||
		len(r.Limits["longFiles"]) != 1 || r.Limits["longFiles"]["cmd/a/large.go"] != 601 {
		t.Fatal(r.Limits)
	}
}

func TestRatchet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "limits.json")
	old := limits{"maps": {"a": 3, "b": 1}}
	reduced := limits{"maps": {"a": 2}}
	if verify(reduced, old, false, path) == nil {
		t.Fatal("riduzione da registrare")
	}
	if err := verify(reduced, old, true, path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved limits
	if err := json.Unmarshal(data, &saved); err != nil || !reflect.DeepEqual(saved, reduced) {
		t.Fatal(string(data))
	}
	for _, bad := range []limits{old, {"maps": {"c": 1}}, {"sql": {"a": 1}}} {
		if verify(bad, saved, true, path) == nil {
			t.Fatalf("aumento consentito: %v", bad)
		}
	}
	if err := verify(saved, reduced, false, path); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(data) {
		t.Fatal("un aumento ha modificato i massimi")
	}
}

// Il catalogo generato delle tabelle si misura ma non decide il massimo dei pacchetti.
func TestTableCatalogueDoesNotSetPackageSize(t *testing.T) {
	root := t.TempDir()
	for path, lines := range map[string]int{tableCatalogue + "/tables_gen.go": 50, "internal/modules/a/a.go": 10} {
		name := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("package a\n"+strings.Repeat("\n", lines-2)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"cmd", "migrations"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r, err := measure(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Limits["packageSize"]; got["lines"] >= 50 || got["lines"] == 0 || r.Packages[tableCatalogue].Files != 1 {
		t.Fatalf("massimi inattesi: %v", r.Limits)
	}
}
