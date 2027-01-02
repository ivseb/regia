//go:build devtools

package itest

import (
	"net/http"
	"slices"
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
	// L'ordine vale su tutti i progetti: a pagine da una riga, i due versi sono l'uno l'inverso dell'altro.
	for _, sort := range []string{"title", "signal"} {
		up, down := pagesOf(u, "/api/v1/projects?sort="+sort, "items", 1, "key"), pagesOf(u, "/api/v1/projects?sort=-"+sort, "items", 1, "key")
		slices.Reverse(down)
		if len(up) != 2 || up[0] == up[1] || sort == "title" && !slices.Equal(up, down) {
			t.Errorf("progetti per %s: %v e, al contrario, %v", sort, up, down)
		}
	}
	if worst := pagesOf(u, "/api/v1/projects?sort=-signal", "items", 1, "key"); worst[0] != key {
		t.Errorf("il semaforo peggiore sta in cima: %v, atteso %s", worst, key)
	}
	u.do("GET", "/api/v1/projects?sort=state", nil, http.StatusUnprocessableEntity)
}
