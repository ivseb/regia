//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// «Dipendenze» ha due tabelle, una di sola architettura e una di ciò che tocca oggetti di lavoro: le divide il server,
// così ognuna ha le sue pagine e nessuna riga resta nascosta dietro quelle dell'altra.
func TestDependenciesAreSplitByTheServer(t *testing.T) {
	e := newAdminEnv(t)
	app := func(name, code string) string {
		return e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": name, "code": code}, http.StatusCreated)["id"].(string)
	}
	hub := app("Zeta hub", "HUB")
	for i := range 3 {
		app(fmt.Sprintf("Zeta %d", i), fmt.Sprintf("Z%d", i))
		e.admin.do("POST", "/api/v1/architecture/relations", map[string]any{"type": "calls_api", "source": fmt.Sprintf("Z%d", i), "target": "HUB"}, http.StatusCreated)
	}
	// Una richiesta che chiama la stessa applicazione: viene prima in ordine alfabetico, ma sta nell'altra tabella.
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Aaa richiesta", "description": "x"}, http.StatusCreated)["id"]
	if _, err := needDB(t).Owner.Exec(context.Background(), `insert into relations (tenant_id, type_id, source_id, target_id)
		select rt.tenant_id, rt.id, $1, $2 from relation_types rt join elements el on el.tenant_id = rt.tenant_id and el.id = $1 where rt.key = 'calls_api'`, req, hub); err != nil {
		t.Fatal(err)
	}
	list := func(query string) (names []string, more bool) {
		res := e.admin.do("GET", "/api/v1/architecture/relations?category=dependency"+query, nil, http.StatusOK)
		for _, it := range res["items"].([]any) {
			names = append(names, it.(map[string]any)["source_name"].(string))
		}
		return names, res["more"] == true
	}
	for _, c := range []struct {
		query string
		want  string
		more  bool
	}{
		{"", "[Aaa richiesta Zeta 0 Zeta 1 Zeta 2]", false},
		{"&scope=architecture&limit=2", "[Zeta 0 Zeta 1]", true},
		{"&scope=architecture&limit=2&offset=2", "[Zeta 2]", false},
		{"&scope=work&limit=2", "[Aaa richiesta]", false},
		{"&scope=work&q=zeta+1", "[]", false},
	} {
		names, more := list(c.query)
		if got := fmt.Sprint(names); got != c.want || more != c.more {
			t.Errorf("%q: %s more=%v, want %s more=%v", c.query, got, more, c.want, c.more)
		}
	}
}
