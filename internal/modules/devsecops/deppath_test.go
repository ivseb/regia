package devsecops

import (
	"slices"
	"testing"
)

const cdxDoc = `{"bomFormat":"CycloneDX","specVersion":"1.5",
 "metadata":{"component":{"bom-ref":"app","name":"orders"}},
 "components":[
  {"bom-ref":"a","name":"express","version":"4.19.2","purl":"pkg:npm/express@4.19.2"},
  {"bom-ref":"b","name":"qs","version":"6.11.0","purl":"pkg:npm/qs@6.11.0","scope":"optional"},
  {"bom-ref":"c","name":"mocha","version":"10.0.0","purl":"pkg:npm/mocha@10.0.0","properties":[{"name":"cdx:npm:package:development","value":"true"}]},
  {"bom-ref":"d","name":"orfano","version":"1.0.0","purl":"pkg:npm/orfano@1.0.0"}],
 "dependencies":[{"ref":"app","dependsOn":["a","c"]},{"ref":"a","dependsOn":["b"]},{"ref":"b","dependsOn":[]}]}`

func TestCycloneDXGrafoEAmbito(t *testing.T) {
	edges, has := cdxEdges([]byte(cdxDoc))
	if !has || len(edges) != 3 {
		t.Fatalf("archi: %v %v", has, edges)
	}
	want := []depEdge{{"", "a"}, {"", "c"}, {"a", "b"}}
	if !slices.Equal(edges, want) {
		t.Fatalf("archi: %v, attesi %v", edges, want)
	}
	cs, _, err := parseCycloneDX([]byte(cdxDoc))
	if err != nil {
		t.Fatal(err)
	}
	scope := map[string]string{}
	for _, c := range cs {
		scope[c.Ref] = c.Scope
	}
	if scope["a"] != "" || scope["b"] != "optional" || scope["c"] != "development" {
		t.Fatalf("ambiti: %v", scope)
	}
	// Senza l'elenco delle dipendenze non c'è grafo: non si inventa.
	if _, has := cdxEdges([]byte(`{"bomFormat":"CycloneDX","components":[{"name":"x","purl":"pkg:npm/x@1"}]}`)); has {
		t.Fatal("grafo dove non c'è")
	}
	// Senza la radice dichiarata, è radice chi dipende da altri senza che altri dipendano da lui.
	e, has := cdxEdges([]byte(`{"dependencies":[{"ref":"b","dependsOn":["c"]},{"ref":"a","dependsOn":["b"]}]}`))
	// a è la radice (nessuno dipende da lui): a→b diventa «dalla radice a b», b→c resta b→c.
	if !has || !slices.Equal(e, []depEdge{{"b", "c"}, {"", "b"}}) {
		t.Fatalf("radice dedotta: %v", e)
	}
}

func TestSPDXGrafo(t *testing.T) {
	doc := `{"spdxVersion":"SPDX-2.3","documentDescribes":["SPDXRef-root"],
	 "packages":[{"SPDXID":"SPDXRef-root","name":"orders"},{"SPDXID":"SPDXRef-a","name":"a"},{"SPDXID":"SPDXRef-b","name":"b"}],
	 "relationships":[
	  {"spdxElementId":"SPDXRef-root","relationshipType":"DEPENDS_ON","relatedSpdxElement":"SPDXRef-a"},
	  {"spdxElementId":"SPDXRef-b","relationshipType":"DEPENDENCY_OF","relatedSpdxElement":"SPDXRef-a"},
	  {"spdxElementId":"SPDXRef-a","relationshipType":"CONTAINS","relatedSpdxElement":"SPDXRef-b"}]}`
	edges, has := spdxEdges([]byte(doc))
	if !has || !slices.Equal(edges, []depEdge{{"", "SPDXRef-a"}, {"SPDXRef-a", "SPDXRef-b"}}) {
		t.Fatalf("archi SPDX: %v %v", has, edges)
	}
	if _, has := spdxEdges([]byte(`{"spdxVersion":"SPDX-2.3","packages":[]}`)); has {
		t.Fatal("grafo dove non c'è")
	}
}

func TestPercorsoPiuCorto(t *testing.T) {
	g := &sbomGraph{roots: []string{"a", "c"}, next: map[string][]string{"a": {"b"}, "b": {"d"}, "c": {"d"}, "d": {"e"}}}
	// d è raggiungibile da a→b→d e da c→d: il più corto passa da c.
	if p := g.shortestPath("d"); !slices.Equal(p, []string{"c", "d"}) {
		t.Fatalf("d: %v", p)
	}
	if p := g.shortestPath("a"); !slices.Equal(p, []string{"a"}) {
		t.Fatalf("diretta: %v", p)
	}
	if p := g.shortestPath("e"); !slices.Equal(p, []string{"c", "d", "e"}) {
		t.Fatalf("e: %v", p)
	}
	if p := g.shortestPath("x"); p != nil {
		t.Fatalf("irraggiungibile: %v", p)
	}
	// Un ciclo non blocca la ricerca.
	cyc := &sbomGraph{roots: []string{"a"}, next: map[string][]string{"a": {"b"}, "b": {"a", "c"}}}
	if p := cyc.shortestPath("c"); !slices.Equal(p, []string{"a", "b", "c"}) {
		t.Fatalf("ciclo: %v", p)
	}
}
