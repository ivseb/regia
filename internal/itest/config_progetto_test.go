package itest

import (
	"net/http"
	"testing"
)

// «Progetto» in sola lettura e indice dei contenuti della Configurazione: la pagina riunisce fasi, cancello,
// documenti, valutazioni e status report; l'indice dice dove si modifica e chi può farlo.
func TestConfigProgetto(t *testing.T) {
	e := newDafareEnv(t)
	admin, pm := e.users["admin"], e.users["pm"]
	list := func(v any) []any { l, _ := v.([]any); return l }

	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/projects/document-plan", map[string]any{
		"settings": map[string]any{"space_key": "DOC", "gate_mode": "warn"},
		"rows":     []map[string]any{{"key": "analisi", "name": "Analisi dei requisiti", "phase": "Analisi", "author_role": "business_owner", "approver_role": "sponsor"}},
	}, http.StatusOK)

	v := admin.do("GET", "/api/v1/configurazione/progetto", nil, http.StatusOK)
	if v["default_template"] == "" || len(list(v["templates"])) < 4 {
		t.Fatalf("modelli di piano: %v", v["templates"])
	}
	gate := list(v["gate"])
	if len(gate) < 1 {
		t.Fatalf("manca il cancello di fase: %v", v["gate"])
	}
	found := false
	for _, g := range gate {
		if g.(map[string]any)["area"] == "project_gate" {
			found = true
		}
	}
	if !found {
		t.Fatalf("nessuna regola dei cancelli di fase: %v", gate)
	}
	docs := v["documents"].(map[string]any)
	if len(list(docs["rows"])) != 1 || docs["gate_mode"] != "warn" {
		t.Fatalf("piano documentale: %v", docs)
	}
	// Chi legge soltanto vede lo stesso quadro (la pagina è di sola lettura).
	if got := pm.do("GET", "/api/v1/configurazione/progetto", nil, http.StatusOK); len(list(got["templates"])) != len(list(v["templates"])) {
		t.Fatalf("il PM vede un quadro diverso: %v", got["templates"])
	}

	// Indice dei contenuti: le regole di «Chi approva», le fasi e i documenti, con chi può modificarli.
	idx := func(who *user) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, it := range list(who.do("GET", "/api/v1/configurazione/contenuti", nil, http.StatusOK)["items"]) {
			m := it.(map[string]any)
			out[m["kind"].(string)+":"+m["name"].(string)] = m
		}
		return out
	}
	a := idx(admin)
	if it := a["policy:Cancello di fase del progetto"]; it == nil || it["can_edit"] != true || it["hash"] == "" {
		t.Fatalf("la regola del cancello non è nell'indice: %v", it)
	}
	if it := a["document:Analisi dei requisiti"]; it == nil || it["context"] != "Analisi" {
		t.Fatalf("il documento del piano non è nell'indice: %v", it)
	}
	if a["phase:Analisi"] == nil {
		t.Fatal("le fasi dei modelli non sono nell'indice")
	}
	b := idx(pm)
	if it := b["policy:Cancello di fase del progetto"]; it == nil || it["can_edit"] != false {
		t.Fatalf("il PM deve vedere la regola ma non poterla modificare: %v", it)
	}
	for k := range b {
		if len(k) > 5 && k[:5] == "gate:" {
			t.Fatalf("il PM non deve vedere i gate di rilascio: %s", k)
		}
	}
}
