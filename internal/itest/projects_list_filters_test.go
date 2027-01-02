//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// checkProjectListFilters controlla che semaforo e parti ferme si filtrino su tutti i progetti e non sulla pagina:
// quello che cerca chi guarda sta dopo un progetto più recente, che riempie da solo la prima pagina.
func checkProjectListFilters(t *testing.T, u *user, key string) {
	t.Helper()
	newer := u.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto senza pensieri", "template": "mixed"}, http.StatusCreated)["key"]
	first := u.do("GET", "/api/v1/projects?limit=1", nil, http.StatusOK)
	if items := asList(first["items"]); len(items) != 1 || asObj(items[0])["key"] != newer || first["more"] != true || first["total"] != 2.0 {
		t.Fatalf("prima pagina senza filtri: %v", first)
	}
	for _, filter := range []string{"attention=true", "held=true", "attention=true&held=true"} {
		page := u.do("GET", "/api/v1/projects?limit=1&"+filter, nil, http.StatusOK)
		if items := asList(page["items"]); len(items) != 1 || asObj(items[0])["key"] != key || page["more"] != false || page["total"] != 1.0 {
			t.Errorf("elenco con %s: %v", filter, page)
		}
		if next := u.do("GET", "/api/v1/projects?limit=1&offset=1&"+filter, nil, http.StatusOK); len(asList(next["items"])) != 0 {
			t.Errorf("seconda pagina con %s: %v", filter, next)
		}
	}
}
