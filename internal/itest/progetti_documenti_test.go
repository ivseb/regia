package itest

import (
	"net/http"
	"strings"
	"testing"
)

// Scheda «Documenti» del progetto (simulazione Voltaria, G16): la scheda di progetto nasce dal modello,
// già collegata al progetto e con le parti note compilate; senza il diritto di scrivere nello spazio non
// si crea; la pagina compare tra i documenti del progetto.
func TestProgettoSchedaDiProgetto(t *testing.T) {
	e := newDafareEnv(t)
	admin := e.users["admin"]
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)

	// Il modello c'è tra quelli di partenza.
	found := false
	for _, x := range admin.do("GET", "/api/v1/kb/spaces/DOC/templates", nil, http.StatusOK)["items"].([]any) {
		if x.(map[string]any)["key"] == "scheda_progetto" {
			found = true
		}
	}
	if !found {
		t.Fatal("manca il modello «Scheda di progetto»")
	}

	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo portale clienti", "template": "agile", "no_phases": true}, http.StatusCreated)
	pk := pj["key"].(string)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": e.users["pm"].member}, http.StatusOK)
	admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "milestone", "title": "Collaudo", "date": "2031-06-30"}, http.StatusCreated)

	// Prima: nessun documento.
	if n := len(admin.do("GET", "/api/v1/kb/elements/"+pk+"/documents", nil, http.StatusOK)["items"].([]any)); n != 0 {
		t.Fatalf("documenti prima: %d", n)
	}
	// Chi non scrive nello spazio non crea la scheda.
	e.users["altro"].do("POST", "/api/v1/projects/"+pk+"/documentation-sheet", map[string]any{"space": "DOC"}, http.StatusForbidden)
	// Lo spazio è obbligatorio.
	admin.do("POST", "/api/v1/projects/"+pk+"/documentation-sheet", map[string]any{}, http.StatusUnprocessableEntity)

	pg := admin.do("POST", "/api/v1/projects/"+pk+"/documentation-sheet", map[string]any{"space": "DOC"}, http.StatusCreated)
	page := pg["page"].(map[string]any)
	title := page["title"].(string)
	if want := pk + " · Nuovo portale clienti: scheda di progetto"; title != want {
		t.Fatalf("titolo %q, atteso %q", title, want)
	}
	if page["template_key"] != "scheda_progetto" {
		t.Fatalf("modello %v", page["template_key"])
	}
	body := page["body"].(string)
	for _, want := range []string{"## Obiettivo e benefici attesi", "## Perimetro", "## Persone e ruoli", "| ruolo | persona |", "| Pm |", "## Piano e milestone", "| Collaudo | 30/06/2031 |", "## Budget", "## Rischi e dipendenze", "## Decisioni", "## Stato"} {
		if !strings.Contains(body, want) {
			t.Errorf("la scheda non contiene %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "{{") {
		t.Errorf("segnaposto rimasti:\n%s", body)
	}
	// Collegata al progetto: compare tra i suoi documenti, e il progetto tra i collegamenti della pagina.
	docs := admin.do("GET", "/api/v1/kb/elements/"+pk+"/documents", nil, http.StatusOK)["items"].([]any)
	if len(docs) != 1 || docs[0].(map[string]any)["key"] != page["key"] || docs[0].(map[string]any)["title"] != title {
		t.Fatalf("documenti del progetto: %v", docs)
	}
	links := pg["links"].([]any)
	if len(links) != 1 || links[0].(map[string]any)["key"] != pk {
		t.Fatalf("collegamenti della pagina: %v", links)
	}
	// Una pagina scritta a mano dal modello non porta le graffe dei segnaposto.
	hand := admin.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "A mano", "template": "scheda_progetto"}, http.StatusCreated)["page"].(map[string]any)
	if strings.Contains(hand["body"].(string), "{{") {
		t.Errorf("segnaposto nella pagina a mano:\n%s", hand["body"])
	}
}
