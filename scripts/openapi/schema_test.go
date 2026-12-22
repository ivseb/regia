package main

import (
	"encoding/json"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

const fixture = `package x

import (
	"encoding/json"
	"time"
)

type Base struct {
	ID   string ` + "`json:\"id\"`" + `
	Note string ` + "`json:\"note,omitempty\"`" + `
}

type Pointer struct {
	Base
	Title   string            ` + "`json:\"title\"`" + `
	Hidden  string            ` + "`json:\"-\"`" + `
	private string
	Next    *Pointer          ` + "`json:\"next\"`" + `
	When    time.Time         ` + "`json:\"when\"`" + `
	Raw     json.RawMessage   ` + "`json:\"raw\"`" + `
	Any     any               ` + "`json:\"any\"`" + `
	Tags    []string          ` + "`json:\"tags\"`" + `
	Items   []Base            ` + "`json:\"items\"`" + `
	Labels  map[string]string ` + "`json:\"labels\"`" + `
	Bag     map[string]any    ` + "`json:\"bag\"`" + `
	Data    []byte            ` + "`json:\"data\"`" + `
	Count   int64             ` + "`json:\"count,string\"`" + `
	Score   float64           ` + "`json:\"score\"`" + `
	Ok      *bool             ` + "`json:\"ok\"`" + `
	Shadow  string            ` + "`json:\"id\"`" + `
}

type Box[T any] struct{ Value T ` + "`json:\"value\"`" + ` }

type Custom struct{}

func (Custom) MarshalJSON() ([]byte, error) { return nil, nil }

type Text struct{}

func (Text) MarshalText() ([]byte, error) { return nil, nil }

type Kind string

type Holder struct {
	C Custom ` + "`json:\"c\"`" + `
	T Text   ` + "`json:\"t\"`" + `
	K Kind   ` + "`json:\"k\"`" + `
}

var BoxOfBase Box[Base]
`

func fixturePackage(t *testing.T) *types.Package {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", fixture, 0)
	if err != nil {
		t.Fatal(err)
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	pkg, err := conf.Check("x", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func component(t *testing.T, g *schemaGen, name string) map[string]any {
	t.Helper()
	for key, s := range g.components {
		if key == "x."+name {
			return roundTrip(t, s)
		}
	}
	t.Fatalf("componente %s assente", name)
	return nil
}

// roundTrip porta lo schema alla forma che esce nel JSON, per confrontarlo senza dettagli di tipo.
func roundTrip(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func property(t *testing.T, s map[string]any, name string) map[string]any {
	t.Helper()
	p, ok := s["properties"].(map[string]any)[name].(map[string]any)
	if !ok {
		t.Fatalf("proprietà %s assente in %v", name, s)
	}
	return p
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestStructTags(t *testing.T) {
	pkg := fixturePackage(t)
	g := newSchemaGen()
	g.schema(pkg.Scope().Lookup("Pointer").Type())
	s := component(t, g, "Pointer")
	props := s["properties"].(map[string]any)
	for _, absent := range []string{"Hidden", "private"} {
		if _, ok := props[absent]; ok {
			t.Errorf("%s non deve comparire", absent)
		}
	}
	required := map[string]bool{}
	for _, r := range s["required"].([]any) {
		required[r.(string)] = true
	}
	if !required["title"] || !required["id"] || required["note"] {
		t.Errorf("required inatteso: %v", required)
	}
	if got := jsonOf(t, property(t, s, "id")); got != `{"type":"string"}` {
		t.Errorf("il campo proprio deve vincere sull'incorporato: %s", got)
	}
	if _, ok := props["note"]; !ok {
		t.Error("il campo incorporato si appiattisce nell'oggetto")
	}
	if len(g.loose) == 0 {
		t.Error("i campi liberi vanno segnalati")
	}
}

func TestFieldTypes(t *testing.T) {
	pkg := fixturePackage(t)
	g := newSchemaGen()
	g.schema(pkg.Scope().Lookup("Pointer").Type())
	s := component(t, g, "Pointer")
	for name, want := range map[string]string{
		"when":   `{"format":"date-time","type":"string"}`,
		"raw":    `{}`,
		"any":    `{}`,
		"tags":   `{"items":{"type":"string"},"type":"array"}`,
		"items":  `{"items":{"$ref":"#/components/schemas/x.Base"},"type":"array"}`,
		"labels": `{"additionalProperties":{"type":"string"},"type":"object"}`,
		"bag":    `{"additionalProperties":true,"type":"object"}`,
		"data":   `{"format":"byte","type":"string"}`,
		"count":  `{"type":"string"}`,
		"score":  `{"type":"number"}`,
		"ok":     `{"type":["boolean","null"]}`,
		"next":   `{"oneOf":[{"$ref":"#/components/schemas/x.Pointer"},{"type":"null"}]}`,
	} {
		if got := jsonOf(t, property(t, s, name)); got != want {
			t.Errorf("%s: %s, atteso %s", name, got, want)
		}
	}
}

func TestCustomEncodings(t *testing.T) {
	pkg := fixturePackage(t)
	g := newSchemaGen()
	g.schema(pkg.Scope().Lookup("Holder").Type())
	s := component(t, g, "Holder")
	for name, want := range map[string]string{"c": `{}`, "t": `{"type":"string"}`, "k": `{"type":"string"}`} {
		if got := jsonOf(t, property(t, s, name)); got != want {
			t.Errorf("%s: %s, atteso %s", name, got, want)
		}
	}
}

func TestGenericNames(t *testing.T) {
	pkg := fixturePackage(t)
	g := newSchemaGen()
	g.schema(pkg.Scope().Lookup("BoxOfBase").Type())
	names := g.componentNames()
	found := false
	for _, n := range names {
		found = found || n == "Box_Base"
	}
	if !found {
		t.Fatalf("nome del tipo generico non trovato: %v", names)
	}
}

func TestRewriteRefsIsIdempotent(t *testing.T) {
	doc := map[string]any{"a": []any{map[string]any{"$ref": refPrefix + "k"}}}
	names := map[string]string{"k": "Name"}
	rewriteRefs(doc, names)
	rewriteRefs(doc, names)
	if got := jsonOf(t, doc); got != `{"a":[{"$ref":"#/components/schemas/Name"}]}` {
		t.Fatalf("riscrittura errata: %s", got)
	}
}
