//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/risk"
	"regia/internal/platform/db"
)

// proposedUnits legge da /me le unità proposte a chi crea un elemento; asks è falso se la domanda non si fa.
func proposedUnits(u *user) (names []string, company string, asks bool) {
	o, ok := u.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"].(map[string]any)["owner_units"].(map[string]any)
	if !ok {
		return nil, "", false
	}
	for _, x := range asList(o["mine"]) {
		names = append(names, asObj(x)["name"].(string))
	}
	company, _ = o["company_id"].(string)
	return names, company, true
}

// Chi crea un elemento si vede proporre il suo reparto: quello di cui fa parte o che guida, o quello del suo team. Senza
// divisioni né reparti non c'è niente da chiedere.
func TestOwnerUnitProposal(t *testing.T) {
	e := newTracEnv(t)
	if _, err := testDB.Owner.Exec(t.Context(), `update org_units set archived = true where tenant_id = $1 and kind in ('division', 'department')`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	if _, _, asks := proposedUnits(e.admin); asks {
		t.Fatal("senza reparti la domanda non si fa")
	}
	company := companyOf(t, e)
	clerk, dev, head := unitMember(t, e, "impiegata"), unitMember(t, e, "sviluppatore"), unitMember(t, e, "capo")
	division := spUnit(t, e, "Divisione clienti", "division", company, head.member)
	claims := spUnit(t, e, "Reparto sinistri", "department", division, "")
	tech := spUnit(t, e, "Reparto sviluppo", "department", division, "")
	var team string
	if err := testDB.Owner.QueryRow(t.Context(), `insert into org_units (tenant_id, name, kind, parent_id) values ($1, 'Squadra app', 'team', $2) returning id::text`, e.tenantID, tech).Scan(&team); err != nil {
		t.Fatal(err)
	}
	e.admin.do("PUT", "/api/v1/org/units/"+claims+"/members/"+clerk.member, map[string]any{"role": "member"}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/org/units/"+team+"/members/"+dev.member, map[string]any{"role": "member"}, http.StatusOK)
	for _, c := range []struct {
		who  *user
		want string
	}{{clerk, "Reparto sinistri"}, {dev, "Reparto sviluppo"}, {head, "Divisione clienti"}} {
		names, all, asks := proposedUnits(c.who)
		if !asks || len(names) != 1 || names[0] != c.want || all != company {
			t.Fatalf("proposta per chi sta in %s: %v (società %q)", c.want, names, all)
		}
	}
	if names, _, asks := proposedUnits(e.admin); !asks || len(names) != 0 {
		t.Fatalf("a chi non sta in un reparto non si propone niente: %v", names)
	}

	// Chi apre richieste solo perché sta nella società le apre anche per il suo reparto, non per quello di un altro.
	mine := clerk.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo modulo sinistri", "unit_id": claims}, http.StatusCreated)["id"].(string)
	clerk.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Per altri", "unit_id": tech}, http.StatusForbidden)
	if got := unitOf(t, mine); got != claims {
		t.Fatalf("unità della richiesta: %q", got)
	}
	// Il responsabile la trova e la modifica senza che nessuno gliela assegni.
	d := head.do("GET", "/api/v1/elements/"+mine, nil, http.StatusOK)
	if d["can_write"] != true {
		t.Fatal("chi guida l'unità non può modificare la richiesta")
	}
}

func unitOf(t *testing.T, element string) (unit string) {
	t.Helper()
	if err := testDB.Owner.QueryRow(context.Background(), `select coalesce(unit_id::text, '') from elements where id = $1`, element).Scan(&unit); err != nil {
		t.Fatal(err)
	}
	return unit
}

// L'unità scelta alla creazione arriva sull'elemento da ogni strada; ciò che nasce da un altro elemento prende la sua.
func TestNewItemsBelongToAUnit(t *testing.T) {
	e := newTracEnv(t)
	if err := testDB.InTenant(t.Context(), e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error { return risk.Provision(t.Context(), tx, e.admin.member) }); err != nil {
		t.Fatal(err)
	}
	claims, tech := spUnit(t, e, "Reparto sinistri", "department", "", ""), spUnit(t, e, "Reparto tecnologia", "department", "", "")
	made := func(path string, body map[string]any) string {
		t.Helper()
		e.admin.do("POST", path, body, http.StatusCreated)
		title := body["title"]
		if title == nil {
			title = body["name"]
		}
		var id string
		if err := testDB.Owner.QueryRow(t.Context(), `select id::text from elements where tenant_id = $1 and title = $2`, e.tenantID, title).Scan(&id); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return id
	}
	for path, body := range map[string]map[string]any{
		"/api/v1/demand/requests":           {"title": "Richiesta", "unit_id": claims},
		"/api/v1/projects":                  {"title": "Progetto", "unit_id": claims},
		"/api/v1/programs":                  {"title": "Programma", "unit_id": claims},
		"/api/v1/risks":                     {"title": "Rischio", "unit_id": claims},
		"/api/v1/incidents":                 {"title": "Incidente", "unit_id": claims},
		"/api/v1/architecture/applications": {"name": "Applicazione", "unit_id": claims},
		"/api/v1/architecture/assets":       {"name": "Asset", "owner_unit_id": claims},
	} {
		if got := unitOf(t, made(path, body)); got != claims {
			t.Errorf("%s: unità %q", path, got)
		}
	}
	e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Altrove", "unit_id": "00000000-0000-0000-0000-000000000001"}, http.StatusUnprocessableEntity)

	// Una sola risposta basta: il reparto che chiede ne risponde, finché la richiesta non passa a un altro.
	req := made("/api/v1/demand/requests", map[string]any{"title": "Denuncia dal telefono", "requesting_unit_id": claims})
	if got := unitOf(t, req); got != claims {
		t.Fatalf("la richiesta non è di chi l'ha chiesta: %q", got)
	}
	e.admin.do("PUT", "/api/v1/elements/"+req+"/unit", map[string]any{"unit_id": tech, "reason": "La realizza la tecnologia"}, http.StatusNoContent)
	if _, err := testDB.Owner.Exec(t.Context(), `insert into approval_requests (tenant_id, element_id, stage, subject, status, requested_by)
		values ($1, $2, 'Prova', 'stage_gate', 'approved', $3)`, e.tenantID, req, e.admin.member); err != nil {
		t.Fatal(err)
	}
	project := e.admin.do("POST", "/api/v1/demand/requests/"+req+"/project", map[string]any{}, http.StatusOK)
	if p, ok := project["project"].(map[string]any); ok {
		project = p
	}
	if got := unitOf(t, project["id"].(string)); got != tech {
		t.Fatalf("il progetto non è di chi risponde della richiesta: %q", got)
	}

	// L'asset ha una sola unità responsabile, da Architettura e dalla scheda.
	asset := made("/api/v1/architecture/assets", map[string]any{"name": "Area clienti"})
	e.admin.do("PATCH", "/api/v1/architecture/assets/"+asset, map[string]any{"owner_unit_id": claims}, http.StatusNoContent)
	if got := unitOf(t, asset); got != claims {
		t.Fatalf("unità dell'asset cambiata da Architettura: %q", got)
	}
	e.admin.do("PUT", "/api/v1/elements/"+asset+"/unit", map[string]any{"unit_id": tech, "reason": "Passa di mano"}, http.StatusNoContent)
	var owner string
	if err := testDB.Owner.QueryRow(t.Context(), `select owner_unit_id::text from ext_logical_asset where element_id = $1`, asset).Scan(&owner); err != nil || owner != tech {
		t.Fatalf("unità dell'asset cambiata dalla scheda: %q %v", owner, err)
	}
}
