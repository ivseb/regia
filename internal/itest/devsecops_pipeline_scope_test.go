//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// Il token della pipeline di un reparto scrive rilasci solo per le applicazioni del reparto e legge solo
// quelle; per un'applicazione di un altro reparto la scrittura è rifiutata e non lascia traccia.
func TestPipelineTokenOnItsApplications(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	unit := func(name string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department"}, http.StatusCreated)["id"].(string)
	}
	payments, claims := unit("Reparto pagamenti"), unit("Reparto sinistri")
	app := func(name, code, unitID string) string {
		id := e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": name, "code": code}, http.StatusCreated)["id"].(string)
		e.admin.do("PUT", "/api/v1/elements/"+id+"/unit", map[string]any{"unit_id": unitID, "reason": "Applicazione del reparto"}, http.StatusNoContent)
		return id
	}
	pay, clm := app("Pagamenti online", "PAY", payments), app("Gestione sinistri", "CLM", claims)
	pipe := unitMember(t, e, "pipeline")
	if _, err := testDB.Owner.Exec(ctx, `with r as (
		  insert into roles (tenant_id, key, name, permissions, scopes) values ($1, 'unit_pipeline', 'Pipeline di reparto',
		    array['devsecops.write', 'element.read'], array['unit']) returning id)
		insert into role_assignments (tenant_id, role_id, member_id, unit_id) select $1, r.id, $2, $3 from r`, e.tenantID, pipe.member, payments); err != nil {
		t.Fatal(err)
	}
	tok := pipe.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI pagamenti"}, http.StatusCreated)["token"].(string)
	release := func(service, code string, want int) {
		t.Helper()
		bearerDo(t, e.url, tok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
			"service": map[string]any{"name": service, "application": code}, "version": "1.0.0", "environment": "prod",
			"at": time.Now().UTC().Format(time.RFC3339)}, want)
	}
	release("pagamenti-api", "PAY", http.StatusAccepted)
	release("sinistri-api", "CLM", http.StatusForbidden)
	var n int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from services where tenant_id = $1 and name = 'sinistri-api'`, e.tenantID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("la scrittura rifiutata non deve lasciare il servizio: %d %v", n, err)
	}
	bearerDo(t, e.url, tok, "GET", "/api/v1/elements/"+pay, nil, http.StatusOK)
	bearerDo(t, e.url, tok, "GET", "/api/v1/elements/"+clm, nil, http.StatusNotFound)
	bearerDo(t, e.url, tok, "POST", "/api/v1/devsecops/service-inventories", map[string]any{"format": "regia.devsecops/v1"}, http.StatusForbidden)
}
