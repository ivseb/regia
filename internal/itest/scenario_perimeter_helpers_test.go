//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// spUnit crea un'unità dell'albero e ne dà l'identificativo.
func spUnit(t *testing.T, e *tracEnv, name, kind, parent, manager string) string {
	t.Helper()
	body := map[string]any{"name": name, "kind": kind}
	if parent != "" {
		body["parent_id"] = parent
	}
	if manager != "" {
		body["manager_id"] = manager
	}
	return e.admin.do("POST", "/api/v1/org/units", body, http.StatusCreated)["id"].(string)
}

// spRole dà l'identificativo del ruolo del catalogo con quella chiave.
func spRole(t *testing.T, e *tracEnv, key string) string {
	t.Helper()
	var id string
	if err := testDB.Owner.QueryRow(context.Background(), `select id::text from roles where tenant_id = $1 and key = $2`, e.tenantID, key).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// spGrant scrive un incarico su un'unità per una persona, come farebbe un'importazione.
func spGrant(t *testing.T, e *tracEnv, member, unit, roleKey string) {
	t.Helper()
	if _, err := testDB.Owner.Exec(context.Background(), `insert into role_assignments (tenant_id, role_id, member_id, unit_id)
		values ($1, $2, $3, $4)`, e.tenantID, spRole(t, e, roleKey), member, unit); err != nil {
		t.Fatal(err)
	}
}

// spExec esegue un comando SQL di preparazione con i diritti del proprietario.
func spExec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := testDB.Owner.Exec(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

// spOpen dà il numero di elementi aperti che la persona vede per lo spazio nell'elenco dei team.
func spOpen(t *testing.T, u *user, space string) float64 {
	t.Helper()
	for _, it := range cList(u.do("GET", "/api/v1/work/spaces", nil, http.StatusOK)["items"]) {
		if cObj(it)["key"] == space {
			return cObj(it)["open"].(float64)
		}
	}
	return -1
}
