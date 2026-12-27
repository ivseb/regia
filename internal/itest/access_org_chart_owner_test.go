//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// L'organigramma decide anche i permessi: chi tiene i budget lo legge e basta, chi ne ha l'incarico lo modifica senza
// poterne uscire con più accessi di prima.
func TestOrgChartOwner(t *testing.T) {
	e := newTracEnv(t)
	other := unitMember(t, e, "collega")
	claims := spUnit(t, e, "Reparto sinistri", "department", "", "")
	payments := spUnit(t, e, "Reparto pagamenti", "department", "", other.member)

	finance := unitMember(t, e, "finanza")
	if _, err := testDB.Owner.Exec(context.Background(), `insert into role_assignments (tenant_id, role_id, member_id) values ($1, $2, $3)`,
		e.tenantID, spRole(t, e, "finance"), finance.member); err != nil {
		t.Fatal(err)
	}
	finance.do("GET", "/api/v1/org/units", nil, http.StatusOK)
	finance.do("POST", "/api/v1/org/units", map[string]any{"name": "Abusiva", "kind": "department"}, http.StatusForbidden)
	finance.do("PATCH", "/api/v1/org/units/"+claims, map[string]any{"manager_id": finance.member}, http.StatusForbidden)
	finance.do("POST", "/api/v1/org/units/"+claims+"/move", map[string]any{"parent_id": payments}, http.StatusForbidden)
	finance.do("PUT", "/api/v1/org/units/"+claims+"/members/"+finance.member, map[string]any{"role": "manager"}, http.StatusForbidden)

	owner := unitMember(t, e, "gestore")
	e.admin.do("POST", "/api/v1/config-owners", map[string]any{"area": "organization", "member_id": owner.member}, http.StatusCreated)
	mine := owner.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto nuovo", "kind": "department", "manager_id": owner.member}, http.StatusCreated)["id"].(string)
	owner.do("PATCH", "/api/v1/org/units/"+claims, map[string]any{"name": "Sinistri", "manager_id": other.member}, http.StatusOK)

	// Le strade per darsi da solo un accesso: nominarsi, farlo dalle persone, portare un'unità sotto la propria.
	owner.do("PATCH", "/api/v1/org/units/"+claims, map[string]any{"manager_id": owner.member}, http.StatusUnprocessableEntity)
	owner.do("PUT", "/api/v1/org/units/"+claims+"/members/"+owner.member, map[string]any{"role": "manager"}, http.StatusUnprocessableEntity)
	owner.do("POST", "/api/v1/org/units/"+claims+"/move", map[string]any{"parent_id": mine}, http.StatusUnprocessableEntity)
	// Chi vede e quale ruolo riceve chi sta nell'unità sono regole d'accesso.
	owner.do("PATCH", "/api/v1/org/units/"+claims, map[string]any{"visibility": "open"}, http.StatusForbidden)
	owner.do("PATCH", "/api/v1/org/units/"+claims, map[string]any{"member_role_id": spRole(t, e, "editor")}, http.StatusForbidden)

	var manager string
	if err := testDB.Owner.QueryRow(context.Background(), `select manager_id::text from org_units where id = $1`, claims).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if manager != other.member {
		t.Fatalf("il responsabile è cambiato: %s", manager)
	}
}

// Le aree del menu: la proposta segue il ruolo, la scelta dell'organizzazione la sostituisce e si può tornare indietro.
func TestRoleMenuAreas(t *testing.T) {
	e := newTracEnv(t)
	person := unitMember(t, e, "finanza")
	role := spRole(t, e, "finance")
	e.admin.do("POST", "/api/v1/admin/roles/"+role+"/assignments", map[string]any{"member_id": person.member}, http.StatusCreated)
	areas := func() map[string]bool {
		out := map[string]bool{}
		for _, a := range person.do("GET", "/api/v1/me/profile", nil, http.StatusOK)["areas"].([]any) {
			out[a.(string)] = true
		}
		return out
	}
	if a := areas(); !a["demand"] || !a["projects"] || a["devsecops"] || a["delivery"] || a["grc"] {
		t.Fatalf("aree proposte: %v", a)
	}
	path := "/api/v1/admin/roles/" + role + "/menu-areas"
	person.do("PUT", path, map[string]any{"areas": []string{"devsecops"}}, http.StatusForbidden)
	e.admin.do("PUT", path, map[string]any{"areas": []string{"inventata"}}, http.StatusUnprocessableEntity)
	e.admin.do("PUT", path, map[string]any{"areas": []string{"demand", "architecture"}}, http.StatusNoContent)
	if a := areas(); !a["architecture"] || a["projects"] {
		t.Fatalf("aree scelte: %v", a)
	}
	e.admin.do("PUT", path, map[string]any{"areas": nil}, http.StatusNoContent)
	if a := areas(); a["architecture"] || !a["projects"] {
		t.Fatalf("ritorno alla proposta: %v", a)
	}
}
