//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// I cicli letti da ALM spariscono con la loro integrazione, mentre le accettazioni tengono fermo il ciclo su cui sono
// nate. Le due cose non si scontrano perché un ciclo di ALM non entra mai in un'accettazione, né da solo né nel piano
// di un ciclo di Regia.
func TestALMCyclesStayOutOfAcceptances(t *testing.T) {
	e := newTracEnv(t)
	const cycles = "/api/v1/testing/cycles"
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini online", "code": "ORD"}, http.StatusCreated)
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale ordini", "template": "mixed"}, http.StatusCreated)
	native := e.qa.do("POST", cycles, map[string]any{"name": "UAT", "application": "ORD", "version": "1.0.0", "change_number": "CHG-1",
		"kind": "acceptance", "project": project["key"]}, http.StatusCreated)["id"].(string)
	// Il ciclo di ALM ha tutto ciò che serve a un'accettazione: cambia solo la provenienza.
	var integration, imported string
	if err := testDB.Owner.QueryRow(t.Context(), `insert into integrations (tenant_id, id, kind, name, config, active)
		values ($1, gen_random_uuid(), 'alm', 'ALM collaudo', '{}', true) returning id::text`, e.tenantID).Scan(&integration); err != nil {
		t.Fatal(err)
	}
	if err := testDB.Owner.QueryRow(t.Context(), `insert into test_sets (tenant_id, id, origin, integration_id, source_key, name, release, change_number,
			cycle_kind, application_element_id, project_element_id)
		select tenant_id, gen_random_uuid(), 'alm', $2::uuid, 'alm-1', 'UAT da ALM', release, change_number, cycle_kind, application_element_id, project_element_id
		from test_sets where id = $1::uuid returning id::text`, native, integration).Scan(&imported); err != nil {
		t.Fatal(err)
	}
	refused := func(what string, r rawResp) {
		t.Helper()
		if r.status != http.StatusUnprocessableEntity && r.status != http.StatusNotFound {
			t.Fatalf("%s: %d %s", what, r.status, r.body)
		}
	}
	refused("accettazione di un ciclo di ALM", e.admin.doRaw("POST", cycles+"/"+imported+"/acceptance", nil))
	refused("piano di accettazione su un ciclo di ALM", e.admin.doRaw("PUT", cycles+"/"+imported+"/acceptance-plan", map[string]any{"revision": 0, "days": 5, "targets": []any{}}))
	if _, err := testDB.Owner.Exec(t.Context(), `delete from integrations where id = $1`, integration); err != nil {
		t.Fatalf("l'integrazione non si elimina: %v", err)
	}
	var left int
	if err := testDB.Owner.QueryRow(t.Context(), `select count(*) from test_sets where tenant_id = $1`, e.tenantID).Scan(&left); err != nil || left != 1 {
		t.Fatalf("cicli rimasti: %d %v", left, err)
	}
}
