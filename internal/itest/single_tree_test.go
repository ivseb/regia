//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Un team è un'unità dell'organigramma: sta sotto la sua divisione, ha un solo responsabile
// (lo stesso per le API dei team e per quelle dell'organigramma) e la capacità viene dalle
// ore delle persone per la loro allocazione.
func TestTeamIsUnitOfSingleTree(t *testing.T) {
	e := newAdminEnv(t)
	d := needDB(t)
	ctx := context.Background()
	lead := e.createMember("lead", "viewer")
	other := e.createMember("other", "viewer")
	dev := e.createMember("dev", "viewer")

	div := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Tecnologia", "kind": "division"}, http.StatusCreated)["id"].(string)
	team := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Pagamenti", "lead_id": lead.member, "parent_id": div}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Sotto un team", "parent_id": team}, http.StatusUnprocessableEntity)

	var node map[string]any
	for _, it := range cList(e.admin.do("GET", "/api/v1/org/units", nil, http.StatusOK)["items"]) {
		if u := cObj(it); u["id"] == team {
			node = u
		}
	}
	if node == nil || node["kind"] != "team" || node["parent_id"] != div || node["manager_id"] != lead.member {
		t.Fatalf("il team nell'organigramma: %v", node)
	}
	e.admin.do("PATCH", "/api/v1/org/units/"+team, map[string]any{"kind": "department"}, http.StatusUnprocessableEntity)

	// 40 ore al 50% = 20 ore, due giorni e mezzo.
	e.admin.do("PUT", "/api/v1/work/teams/"+team+"/members", map[string]any{"member_id": dev.member, "allocation_pct": 50}, http.StatusOK)
	teamRow := func() map[string]any {
		for _, it := range cList(e.admin.do("GET", "/api/v1/teams", nil, http.StatusOK)["items"]) {
			if r := cObj(it); r["id"] == team {
				return r
			}
		}
		t.Fatal("team non elencato")
		return nil
	}
	if c := teamRow()["capacity_days_week"]; c != 2.5 {
		t.Fatalf("capacità calcolata dalle persone: %v", c)
	}

	// Il responsabile dato dall'organigramma è quello che vedono i team, e sostituisce il precedente.
	e.admin.do("PUT", "/api/v1/org/units/"+team+"/members/"+other.member, map[string]any{"role": "manager"}, http.StatusOK)
	if r := teamRow(); r["lead_id"] != other.member {
		t.Fatalf("responsabile unico: %v", r)
	}

	// Chi guida un team indica la funzione di una persona solo se manca: decide la tariffa ovunque.
	if _, err := d.Owner.Exec(ctx, "update members set job_profile = 'architetto' where id = $1", dev.member); err != nil {
		t.Fatal(err)
	}
	other.do("PUT", "/api/v1/work/teams/"+team+"/members", map[string]any{"member_id": dev.member, "role": "stagista"}, http.StatusOK)
	var profile string
	if err := d.Owner.QueryRow(ctx, "select job_profile from members where id = $1", dev.member).Scan(&profile); err != nil || profile != "architetto" {
		t.Fatalf("funzione cambiata da chi guida un solo team: %q %v", profile, err)
	}
}

// Un programma è un'unità dell'unico albero: sta sotto l'unità che legge, la guida il suo
// responsabile, e chi fa parte di quell'unità (anche di una sotto-unità, se scelto) ha la lettura.
func TestProgramIsUnitUnderLinkedUnit(t *testing.T) {
	e := newAdminEnv(t)
	dept := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto canali", "kind": "department"}, http.StatusCreated)["id"].(string)
	team := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Squadra app", "kind": "department", "parent_id": dept}, http.StatusCreated)["id"].(string)
	lead := e.createMember("guida", "viewer")
	inTeam := e.createMember("nellasquadra", "viewer")
	e.admin.do("PUT", "/api/v1/org/units/"+team+"/members/"+inTeam.member, map[string]any{"role": "member"}, http.StatusOK)
	input := map[string]any{"name": "Programma app", "owner": lead.member, "mode": "restricted", "unit": dept, "descendants": false, "reason": "Avvio"}
	id := e.admin.do("POST", "/api/v1/org/programs/configuration", input, http.StatusOK)["id"].(string)

	var program map[string]any
	for _, u := range cList(e.admin.do("GET", "/api/v1/org/units", nil, http.StatusOK)["items"]) {
		if cObj(u)["id"] == id {
			program = cObj(u)
		}
	}
	if program == nil || program["kind"] != "program" || program["parent_id"] != dept || program["manager_id"] != lead.member {
		t.Fatalf("il programma non sta sotto l'unità collegata: %v", program)
	}
	programs := func(u *user) int {
		return len(cList(u.do("GET", "/api/v1/org/programs", nil, http.StatusOK)["programs"]))
	}
	if programs(inTeam) != 0 {
		t.Fatal("una sotto-unità legge il programma senza «con le sotto-unità»")
	}
	input["id"], input["revision"], input["descendants"] = id, 1, true
	e.admin.do("POST", "/api/v1/org/programs/configuration", input, http.StatusOK)
	if programs(inTeam) != 1 || programs(lead) != 1 {
		t.Fatal("con le sotto-unità chi è nella squadra non legge il programma")
	}
}
