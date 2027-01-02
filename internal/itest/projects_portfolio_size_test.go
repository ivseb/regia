//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// copyElement aggiunge n copie di un elemento e della sua riga in table. Si scrivono nel database: crearne centinaia
// dall'API allungherebbe la suite senza provare altro.
func copyElement(t *testing.T, tenant, id any, table string, n int) {
	t.Helper()
	if _, err := needDB(t).Owner.Exec(context.Background(), `with n as (select i, gen_random_uuid() as id from generate_series(1, $3::int) i),
		el as (insert into elements select (jsonb_populate_record(x, jsonb_build_object('id', n.id, 'number', x.number + n.i, 'ref', x.ref || '-' || n.i))).*
			from elements x, n where x.tenant_id = $1 and x.id = $2)
		insert into `+table+` select (jsonb_populate_record(x, jsonb_build_object('element_id', n.id))).* from `+table+` x, n where x.tenant_id = $1 and x.element_id = $2`,
		tenant, id, n); err != nil {
		t.Fatal(err)
	}
}

// Semafori, roadmap e pagina iniziale contano tutti i progetti leggibili, anche quando sono centinaia.
func TestPortfolioHasEveryProject(t *testing.T) {
	e := newOndata3bEnv(t, nil)
	admin := e.users["admin"]
	id := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto", "template": "mixed"}, http.StatusCreated)["id"]
	const copies = 204
	copyElement(t, e.ten.TenantID, id, "ext_project", copies)
	if n := len(asList(admin.do("GET", "/api/v1/projects/portfolio", nil, http.StatusOK)["projects"])); n != copies+1 {
		t.Errorf("progetti nel portafoglio: %d, attesi %d", n, copies+1)
	}
}

// Chi collega due progetti sceglie fra tutte le milestone aperte degli altri: una che manca non si può cercare altrove.
func TestEveryOpenMilestoneCanBeADependency(t *testing.T) {
	e := newOndata3bEnv(t, nil)
	admin := e.users["admin"]
	project := func(title string) string {
		return admin.do("POST", "/api/v1/projects", map[string]any{"title": title, "template": "agile", "no_phases": true}, http.StatusCreated)["key"].(string)
	}
	from, to := project("Da cui si dipende"), project("Che dipende")
	path := "/api/v1/projects/" + to + "/dependency-candidates"
	before := len(asList(admin.do("GET", path, nil, http.StatusOK)["items"]))
	m := admin.do("POST", "/api/v1/projects/"+from+"/items", map[string]any{"kind": "milestone", "title": "Consegna", "date": "2031-03-31"}, http.StatusCreated)
	const copies = 304
	copyElement(t, e.ten.TenantID, m["id"], "ext_milestone", copies)
	if n := len(asList(admin.do("GET", path, nil, http.StatusOK)["items"])); n != before+copies+1 {
		t.Errorf("milestone proposte: %d, attese %d", n, before+copies+1)
	}
}
