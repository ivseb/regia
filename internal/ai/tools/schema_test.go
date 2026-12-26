package tools

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Gli schemi degli strumenti (anche quelli delle proposte del server MCP) sono JSON Schema validi per tutti i fornitori: niente elenchi nulli
// (Gemini rifiuta «required»: null), sempre un oggetto con le proprietà.
func TestValidSchemas(t *testing.T) {
	var all []Spec
	for _, tl := range (&Services{}).List() {
		all = append(all, Spec{Name: tl.Name, Schema: tl.Schema})
	}
	// Anche gli strumenti delle proposte del server MCP.
	all = append(all, ProposalSpecs()...)
	for _, tl := range all {
		b, err := json.Marshal(tl.Schema)
		if err != nil {
			t.Fatalf("%s: %v", tl.Name, err)
		}
		if strings.Contains(string(b), "null") {
			t.Errorf("%s: valore nullo nello schema: %s", tl.Name, b)
		}
		if tl.Schema["type"] != "object" || tl.Schema["properties"] == nil {
			t.Errorf("%s: schema non è un oggetto con proprietà: %s", tl.Name, b)
		}
	}
}

// I nomi degli strumenti delle proposte non si scontrano con quelli di tools.Services.
func TestUniqueNames(t *testing.T) {
	seen := map[string]bool{}
	for _, tl := range (&Services{}).List() {
		seen[tl.Name] = true
	}
	for _, sp := range ProposalSpecs() {
		if seen[sp.Name] {
			t.Errorf("nome ripetuto: %s", sp.Name)
		}
		seen[sp.Name] = true
		if sp.Description == "" {
			t.Errorf("%s senza descrizione", sp.Name)
		}
	}
}

// «fields» si accetta come oggetto o come testo JSON; altro è un errore leggibile.
func TestFieldsAsText(t *testing.T) {
	for in, want := range map[string]int{`{"fields":{"a":1}}`: 1, `{"fields":"{\"a\":1,\"b\":2}"}`: 2, `{"fields":""}`: 0, `{}`: 0} {
		var x updateIn
		if err := decode([]byte(in), &x); err != nil || len(x.Fields) != want {
			t.Errorf("%s: %v %v", in, x.Fields, err)
		}
	}
	var x updateIn
	if err := decode([]byte(`{"fields":"priorità alta"}`), &x); err == nil || !strings.Contains(err.Error(), "oggetto") {
		t.Errorf("testo non JSON: %v", err)
	}
}

// Le Discovery sono materiale riservato a chi partecipa: lo strumento c'è solo nella chat di una persona entrata in Regia.
// Un client esterno, la wiki e le altre funzioni non lo vedono, e chiamarlo per nome non basta.
func TestDiscoveryToolIsOnlyForTheChat(t *testing.T) {
	s := &Services{}
	has := func(list []Tool) bool {
		return slices.ContainsFunc(list, func(x Tool) bool { return x.Name == ToolDiscovery })
	}
	if has(s.List()) || has(s.ReadOnly()) || has(s.ForChat(Env{})) || !has(s.ForChat(Env{Discovery: true})) {
		t.Fatal("lo strumento delle Discovery è offerto a chi non dovrebbe averlo, o manca alla chat")
	}
	if _, err := s.Prepare(context.Background(), Env{}, ToolDiscovery, nil); err == nil {
		t.Fatal("lo strumento risponde anche fuori dalla chat")
	}
}
