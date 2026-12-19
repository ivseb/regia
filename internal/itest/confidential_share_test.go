//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Dentro un'iniziativa riservata la condivisione di una parte con un'altra unità apre quella parte e ciò che
// contiene a chi lavora nell'unità, ma non la radice riservata né le parti accanto, e la ricerca non le mostra.
func TestShareInsideConfidential(t *testing.T) {
	e := newTracEnv(t)
	dept := func(name string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department"}, http.StatusCreated)["id"].(string)
	}
	payments, claims := dept("Reparto pagamenti"), dept("Reparto sinistri")
	core, _ := teamStory(t, e, "Core", payments, "Lavoro aperto")
	liq, _ := teamStory(t, e, "Liquidazioni", claims, "Perizia online")
	item := func(typ, title, parent string) string {
		return e.admin.do("POST", "/api/v1/work/spaces/"+core+"/items", map[string]any{"type": typ, "title": title, "parent": parent}, http.StatusCreated)["key"].(string)
	}
	root := item("epic", "Fusione riservata", "")
	shared := item("story", "Calcolo dei rimborsi", root)
	beside := item("story", "Accordo con la controparte", root)
	task := item("task", "Formula del rimborso", shared)
	rootID := e.admin.do("GET", "/api/v1/elements/"+root, nil, http.StatusOK)["element"].(map[string]any)["id"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+rootID+"/confidential", map[string]any{"on": true, "members": []string{}}, http.StatusOK)

	worker := unitMember(t, e, "piera")
	if _, err := testDB.Owner.Exec(context.Background(), `insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)`, e.tenantID, teamOf(t, e, liq), worker.member); err != nil {
		t.Fatal(err)
	}
	worker.do("GET", "/api/v1/elements/"+shared, nil, http.StatusNotFound)

	e.admin.do("PUT", "/api/v1/elements/"+shared+"/shares/"+claims, map[string]any{"level": "read", "reason": "Sinistri calcola i rimborsi"}, http.StatusNoContent)
	worker.do("GET", "/api/v1/elements/"+shared, nil, http.StatusOK)
	worker.do("GET", "/api/v1/elements/"+task, nil, http.StatusOK)
	worker.do("GET", "/api/v1/elements/"+root, nil, http.StatusNotFound)
	worker.do("GET", "/api/v1/elements/"+beside, nil, http.StatusNotFound)
	found := worker.doRaw("GET", "/api/v1/elements?q=rimbors", nil).body
	if !strings.Contains(found, shared) || strings.Contains(found, root) {
		t.Fatalf("la ricerca deve mostrare la parte condivisa e non la radice riservata: %s", found)
	}
	if found := worker.doRaw("GET", "/api/v1/elements?q=controparte", nil).body; strings.Contains(found, beside) {
		t.Fatalf("la parte accanto resta riservata: %s", found)
	}

	e.admin.do("DELETE", "/api/v1/elements/"+shared+"/shares/"+claims, nil, http.StatusNoContent)
	worker.do("GET", "/api/v1/elements/"+shared, nil, http.StatusNotFound)
}
