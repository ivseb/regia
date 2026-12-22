package knowledge

import (
	"encoding/json"
	"testing"

	"regia/internal/ai/wiki"
	"regia/internal/modules/knowledge"
)

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestListResponses(t *testing.T) {
	if got := jsonOf(t, listOf([]knowledge.Space{})); got != `{"items":[]}` {
		t.Fatalf("elenco vuoto: %s", got)
	}
	// Un elenco assente resta «null», come con la mappa.
	if got := jsonOf(t, listOf[knowledge.Space](nil)); got != `{"items":null}` {
		t.Fatalf("elenco assente: %s", got)
	}
}

func TestAudienceChoicesJSON(t *testing.T) {
	got := jsonOf(t, audienceChoices{Groups: []knowledge.AudienceOption{{ID: "g", Name: "Squadra", Members: 3}}, Roles: []knowledge.AudienceOption{}})
	if want := `{"groups":[{"id":"g","name":"Squadra","members":3}],"roles":[]}`; got != want {
		t.Fatalf("pubblico: %s", got)
	}
}

func TestWikiResponsesJSON(t *testing.T) {
	if got, want := jsonOf(t, wikiAdded{wikiAddedPage{"p1", "Titolo", 2}}), `{"page":{"id":"p1","title":"Titolo","version":2}}`; got != want {
		t.Fatalf("aggiunta: %s", got)
	}
	if got, want := jsonOf(t, wikiPromoted{"DOC-1"}), `{"key":"DOC-1"}`; got != want {
		t.Fatalf("promossa: %s", got)
	}
	// Le condivisioni di una pagina propria senza nessuno restano «null» se assenti, come prima.
	if got, want := jsonOf(t, wikiOwnPageDetail{Page: nil, Refs: []wiki.Ref{}}), `{"page":null,"refs":[],"shares":null}`; got != want {
		t.Fatalf("pagina propria: %s", got)
	}
	if got, want := jsonOf(t, wikiPageDetail{Refs: nil}), `{"page":null,"refs":null}`; got != want {
		t.Fatalf("pagina condivisa: %s", got)
	}
}

func TestWikiHomeKeyOrder(t *testing.T) {
	got := jsonOf(t, wikiHome{Pages: []wiki.Summary{}, Shared: []wiki.Summary{}, ContextTokens: 10})
	// Le chiavi escono in ordine alfabetico, come con la mappa.
	want := `{"ai":{"ready":false,"masked":false},"context_tokens":10,"pages":[],"shared":[],"state":`
	if len(got) < len(want) || got[:len(want)] != want {
		t.Fatalf("home della wiki: %s", got)
	}
}
