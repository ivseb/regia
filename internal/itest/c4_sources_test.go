//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Il diagramma C4 dice da dove vengono i riquadri: il riepilogo delle fonti conta ciò che il
// calcolo ha trovato per quella radice e quel livello, e segue i dati.
func TestC4DiagramsSources(t *testing.T) {
	srv := c4Server(t)
	e := newEAEnv(t, srv.URL, "c4fonti")
	arch := e.arch
	const base = "/api/v1/architecture"
	src := func(v map[string]any) map[string]float64 {
		out := map[string]float64{}
		for k, x := range v["c4"].(map[string]any)["sources"].(map[string]any) {
			out[k] = x.(float64)
		}
		return out
	}

	// F non ha dipendenze, tecnologie né servizi: tutte le fonti del suo livello sono a zero.
	ctx := arch.do("POST", base+"/diagrams/c4", map[string]any{"root_id": e.id("F"), "level": "context"}, http.StatusOK)
	if s := src(ctx); s["dependencies"] != 0 || s["databases"] != 0 || s["services"] != 0 {
		t.Fatalf("fonti di un'applicazione isolata: %v", s)
	}
	cont := arch.do("POST", base+"/diagrams/c4", map[string]any{"root_id": e.id("F"), "level": "container"}, http.StatusOK)
	if s := src(cont); s["assets"] != 1 || s["dependencies"] != 0 || s["services"] != 0 || s["databases"] != 0 || s["technologies"] != 0 {
		t.Fatalf("fonti del container: %v", s)
	}

	// Una dipendenza e un database: le fonti si aggiornano senza toccare il diagramma.
	arch.do("POST", base+"/relations", map[string]any{"type": "calls_api", "source": e.id("F"), "target": e.id("D"),
		"attrs": map[string]any{"protocol": "REST"}}, http.StatusCreated)
	pg := arch.do("POST", base+"/technologies", map[string]any{"name": "PostgreSQL", "version": "16", "category": "Database"}, http.StatusCreated)
	java := arch.do("POST", base+"/technologies", map[string]any{"name": "Java", "version": "21", "category": "Linguaggio"}, http.StatusCreated)
	arch.do("PUT", base+"/applications/"+e.id("F")+"/technologies", map[string]any{"technology_ids": []string{pg["id"].(string), java["id"].(string)}}, http.StatusNoContent)
	after := arch.do("GET", base+"/diagrams/"+cont["id"].(string), nil, http.StatusOK)
	if s := src(after); s["dependencies"] != 1 || s["databases"] != 1 || s["technologies"] != 1 {
		t.Fatalf("fonti dopo le aggiunte: %v", s)
	}

	// Componenti dell'asset Reportistica: un solo modulo, F, e la sua dipendenza.
	var assetID string
	for _, a := range eaItems(arch.do("GET", base+"/assets", nil, http.StatusOK)) {
		if a["name"] == "Reportistica" {
			assetID = a["id"].(string)
		}
	}
	comp := arch.do("POST", base+"/diagrams/c4", map[string]any{"root_id": assetID, "level": "component"}, http.StatusOK)
	if s := src(comp); s["modules"] != 1 || s["dependencies"] != 1 || s["databases"] != 1 {
		t.Fatalf("fonti dei componenti: %v", s)
	}
}
