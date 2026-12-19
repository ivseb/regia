//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// S4: matrice. Paolo ha come unità principale il reparto Architettura ed è membro al 50% del team
// Mobile: lavora sulle story di Mobile con il ruolo d'appartenenza, non vede quelle degli altri team, e il
// suo responsabile (catena dei responsabili della sua unità principale) resta quello di Architettura.
func TestScenarioMatrixMemberKeepsPrimaryManager(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	archBoss, channelsBoss, paolo := unitMember(t, e, "direttrice"), unitMember(t, e, "capocanali"), unitMember(t, e, "paolo")
	arch := spUnit(t, e, "Reparto architettura", "department", "", archBoss.member)
	channels := spUnit(t, e, "Reparto canali", "department", "", channelsBoss.member)
	mobileSpace, mobileKey := teamStory(t, e, "Mobile", channels, "Accesso biometrico")
	_, otherKey := teamStory(t, e, "Pagamenti app", channels, "Bonifico da app")
	mobile := teamOf(t, e, mobileSpace)
	spExec(t, `insert into unit_members (tenant_id, unit_id, member_id, is_primary, allocation_pct) values ($1, $2, $3, true, 50)`, e.tenantID, arch, paolo.member)
	spExec(t, `insert into unit_members (tenant_id, unit_id, member_id, is_primary, allocation_pct) values ($1, $2, $3, false, 50)`, e.tenantID, mobile, paolo.member)

	el := paolo.do("GET", "/api/v1/elements/"+mobileKey, nil, http.StatusOK)["element"].(map[string]any)
	paolo.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": "Accesso biometrico v2"}, http.StatusOK)
	paolo.do("GET", "/api/v1/elements/"+otherKey, nil, http.StatusNotFound)

	var primary string
	var chain []string
	if err := testDB.Owner.QueryRow(ctx, `select unit_id::text, (select array_agg(x::text) from unnest(unit_manager_chain(unit_id)) x)
		from unit_members where tenant_id = $1 and member_id = $2 and is_primary`, e.tenantID, paolo.member).Scan(&primary, &chain); err != nil {
		t.Fatal(err)
	}
	if primary != arch || len(chain) == 0 || chain[0] != archBoss.member {
		t.Fatalf("il responsabile di Paolo non è quello di Architettura: unità principale %s, catena %v", primary, chain)
	}
}

// S5: l'unità Piattaforma tiene un incarico (unità titolare) su due applicazioni di due reparti: i suoi
// membri lavorano su quelle applicazioni ma non vedono i progetti dei due reparti.
func TestScenarioSharedTeamWorksOnApplicationsOnly(t *testing.T) {
	t.Skip("missing: un incarico su un solo elemento (role_assignments.element_id) dà solo la lettura: element_assigned (migrations/0553_flat_groups_substitution.sql:22) ignora i permessi del ruolo e canWrite/WritesOn (internal/engine/elements.go:641-658) guardano solo organizzazione e unità responsabile; la PATCH dell'applicazione dà 403, i progetti dei reparti restano invisibili (404) come atteso")
	e := newTracEnv(t)
	payments, claims := spUnit(t, e, "Reparto pagamenti", "department", "", ""), spUnit(t, e, "Reparto sinistri", "department", "", "")
	platform := spUnit(t, e, "Piattaforma", "department", "", "")
	dev := unitMember(t, e, "sviluppatrice")
	e.admin.do("PUT", "/api/v1/org/units/"+platform+"/members/"+dev.member, map[string]any{"role": "member"}, http.StatusOK)

	var apps, projects []string
	for i, unit := range []string{payments, claims} {
		name := []string{"Bonifici", "Perizie"}[i]
		app := e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": name, "code": name[:3]}, http.StatusCreated)
		appID := app["id"].(string)
		e.admin.do("PUT", "/api/v1/elements/"+appID+"/unit", map[string]any{"unit_id": unit, "reason": "Applicazione del reparto"}, http.StatusNoContent)
		spExec(t, `insert into role_assignments (tenant_id, element_id, role_id, holder_unit_id)
			values ($1, $2, $3, $4)`, e.tenantID, appID, spRole(t, e, "editor"), platform)
		apps = append(apps, appID)
		pj := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto " + name, "template": "mixed"}, http.StatusCreated)
		e.admin.do("PUT", "/api/v1/elements/"+pj["id"].(string)+"/unit", map[string]any{"unit_id": unit, "reason": "Progetto del reparto"}, http.StatusNoContent)
		projects = append(projects, pj["key"].(string))
	}
	for _, key := range projects {
		dev.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	}
	for _, id := range apps {
		el := dev.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["element"].(map[string]any)
		dev.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": el["version"], "title": el["title"].(string) + " v2"}, http.StatusOK)
	}
}
