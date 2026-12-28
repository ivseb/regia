//go:build devtools

package itest

import (
	"context"
	"testing"
	"time"
)

// begin crea una Discovery senza dirne il nome e ci sposta l'ambiente di prova.
func (e *notebookEnv) begin(text, kind string) {
	e.t.Helper()
	const path = "/api/v1/discovery"
	id := e.owner.do("POST", path, map[string]any{"tenant": e.tenantID, "action": "create", "text": text, "kind": kind}, 200)["id"].(string)
	e.url = path + "/" + id
}

func (e *notebookEnv) space(u *user) map[string]any {
	e.t.Helper()
	return u.do("GET", e.url, nil, 200)["space"].(map[string]any)
}

func (e *notebookEnv) waitNamed() map[string]any {
	e.t.Helper()
	var h map[string]any
	for range 100 {
		if h = e.space(e.owner); h["naming"] == false {
			return h
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.t.Fatalf("nome non proposto: %v", h)
	return nil
}

func (e *notebookEnv) intent(u *user, body map[string]any, status int) {
	e.t.Helper()
	e.send(u, 1, "intent", map[string]any{"intent": body}, status)
}

const story = "I clienti chiamano per sapere a che punto è il loro sinistro. Vorrebbero vederlo da soli."

func TestDiscoveryNameWithoutAI(t *testing.T) {
	e := newNotebookEnv(t, "dnam")
	first := e.url
	const path = "/api/v1/discovery"
	// Da niente non si comincia; dai soli file sì, perché arrivano subito dopo.
	e.owner.do("POST", path, map[string]any{"tenant": e.tenantID, "action": "create"}, 422)
	e.owner.do("POST", path, map[string]any{"tenant": e.tenantID, "action": "create", "title": "Solo il nome"}, 422)
	e.begin("", "files")
	if h := e.space(e.owner); h["title"] != "Nuova Discovery" || h["goal"] != "" || h["title_by"] != "text" {
		t.Fatal(h)
	}
	e.begin(story, "")
	h := e.space(e.owner)
	if h["title"] != "I clienti chiamano per sapere a che punto è il loro sinistro" || h["goal"] != story || h["title_by"] != "text" {
		t.Fatal(h)
	}
	e.intent(e.owner, map[string]any{}, 422)
	e.intent(e.owner, map[string]any{"title": "  "}, 422)
	e.intent(e.owner, map[string]any{"title": "Stato del sinistro"}, 200)
	if h = e.space(e.owner); h["title"] != "Stato del sinistro" || h["goal"] != story || h["title_by"] != "person" || h["naming"] != false {
		t.Fatal(h)
	}

	// Chi modifica cambia nome e problema, chi legge no; chi aveva davanti un testo superato viene fermato.
	e.url = first
	e.intent(e.reader, map[string]any{"title": "No", "was_title": "Come evolve Regia"}, 403)
	e.intent(e.stranger, map[string]any{"title": "No", "was_title": "Come evolve Regia"}, 404)
	e.intent(e.editor, map[string]any{"title": "Regia fra un anno", "was_title": "Come evolve Regia"}, 200)
	e.intent(e.owner, map[string]any{"title": "Altro", "was_title": "Come evolve Regia"}, 409)
	e.intent(e.owner, map[string]any{"goal": "Decidere entro maggio", "was_goal": "Decidere entro aprile"}, 200)
	if h = e.space(e.owner); h["title"] != "Regia fra un anno" || h["goal"] != "Decidere entro maggio" {
		t.Fatal(h)
	}
}

func TestDiscoveryNameProposedByAI(t *testing.T) {
	e := newNotebookEnv(t, "dnai")
	discoveryModel(e.sgEnv)
	e.begin(story, "")
	h := e.waitNamed()
	if h["title"] != "Nome: vederlo da soli" || h["title_by"] != "ai" || h["goal"] != story || h["goal_by"] != "person" {
		t.Fatal(h)
	}
	if spent := e.owner.do("GET", e.url, nil, 200)["assistant"].(map[string]any)["spent"].(float64); spent < 0 {
		t.Fatal(spent)
	}
	// Una proposta non è un conflitto per chi stava già scrivendo, e tenerla la fa propria.
	e.intent(e.owner, map[string]any{"title": "Stato del sinistro", "was_title": "Prime parole…"}, 200)
	if h = e.space(e.owner); h["title"] != "Stato del sinistro" || h["title_by"] != "person" {
		t.Fatal(h)
	}
}

func TestDiscoveryNameComesFromTheFiles(t *testing.T) {
	e := newNotebookEnv(t, "dnfi")
	discoveryModel(e.sgEnv)
	e.begin("", "files")
	e.file(e.owner, "reclami.txt", "Le foto si rifanno due volte su tre", map[string]string{"kind": "document", "consent": "true"}, 201)
	files := e.url
	// I file caricati insieme si aspettano: solo quando non ne arrivano più si legge.
	if h := e.space(e.owner); h["naming"] != true || h["goal"] != "" {
		t.Fatal(h)
	}
	if _, err := testDB.Owner.Exec(context.Background(), `update discovery_sources set added=now()-interval '20 sec' where tenant_id=$1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	e.begin(story, "")
	e.url = files
	h := e.waitNamed()
	if h["title"] != "Nome dai file" || h["title_by"] != "ai" || h["goal"] != "Dai file: Le foto si rifanno due volte su tre" || h["goal_by"] != "ai" {
		t.Fatal(h)
	}
}
