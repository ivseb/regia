//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// Revisione per responsabile: la campagna con la parte «incarichi su unità e oggetti» assegna a ogni responsabile
// le voci del suo perimetro; nessuno rivede il proprio incarico; «togli» revoca davvero; alla chiusura
// l'esito diventa evidenza di conformità.
func TestAccessReviewByUnitManager(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	roleID := func(key string) string {
		var id string
		if err := testDB.Owner.QueryRow(ctx, `select id::text from roles where tenant_id = $1 and key = $2`, e.tenantID, key).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	editor := roleID("editor")
	capo1, capo2 := unitMember(t, e, "capo1"), unitMember(t, e, "capo2")
	anna, bruno, carla := unitMember(t, e, "anna"), unitMember(t, e, "bruno"), unitMember(t, e, "carla")
	unit := func(name, manager string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department", "manager_id": manager}, http.StatusCreated)["id"].(string)
	}
	d1, d2 := unit("Reparto uno", capo1.member), unit("Reparto due", capo2.member)
	_, story1 := teamStory(t, e, "Team uno", d1, "Lavoro del reparto uno")
	teamStory(t, e, "Team due", d2, "Lavoro del reparto due")
	assign := func(unitID, member string) {
		e.admin.do("POST", "/api/v1/org/units/"+unitID+"/assignments", map[string]any{"role_id": editor, "member_id": member, "reason": "Prova"}, http.StatusCreated)
	}
	assign(d1, anna.member)
	assign(d1, capo1.member)
	assign(d2, bruno.member)
	// Un incarico su un oggetto: il revisore è il responsabile dell'unità responsabile dell'oggetto.
	app := e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Gestione sinistri", "code": "SIN"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/elements/"+app["id"].(string)+"/unit", map[string]any{"unit_id": d2, "reason": "Applicazione del reparto"}, http.StatusNoContent)
	e.admin.do("PUT", "/api/v1/elements/"+app["key"].(string)+"/stakeholders/business_owner", map[string]any{"reason": "Prova", "member_id": carla.member}, http.StatusOK)

	anna.do("GET", "/api/v1/elements/"+story1, nil, http.StatusOK)
	c := e.admin.do("POST", "/api/v1/access-reviews", map[string]any{"kind": "regia", "title": "Incarichi dei reparti",
		"scope": map[string]any{"parts": []string{"unit_assignments"}}}, http.StatusCreated)
	ref := fmt.Sprint(c["number"])
	e.admin.do("POST", "/api/v1/access-reviews/"+ref+"/launch", nil, http.StatusOK)
	all := itemsOf(e.admin, ref, "")
	reviewer := func(subject string) string {
		it := findItem(all, "unit_assignment", subject, "")
		if it == nil {
			t.Fatalf("manca la voce di %s: %s", subject, jsonString(all))
		}
		r, _ := cObj(it["reviewer"])["id"].(string)
		return r
	}
	if got := reviewer("anna"); got != capo1.member {
		t.Fatalf("revisore di Anna: %s", got)
	}
	if got := reviewer("bruno"); got != capo2.member {
		t.Fatalf("revisore di Bruno: %s", got)
	}
	if got := reviewer("carla"); got != capo2.member {
		t.Fatalf("revisore dell'incarico sull'oggetto: %s", got)
	}
	// Il responsabile non rivede il proprio incarico: la voce va a chi lancia la campagna.
	if got := reviewer("capo1"); got == capo1.member || got != e.admin.member {
		t.Fatalf("revisore del responsabile: %s", got)
	}

	// Il responsabile vede e decide solo le sue voci, anche senza il permesso di revisione.
	mine := itemsOf(capo1, ref, "")
	if len(mine) != 1 || mine[0]["subject"] != "anna" || mine[0]["can_decide"] != true {
		t.Fatalf("voci del responsabile: %s", jsonString(mine))
	}
	own := findItem(all, "unit_assignment", "capo1", "")["id"].(string)
	if r := capo1.doRaw("POST", "/api/v1/access-reviews/"+ref+"/decide", map[string]any{"ids": []string{own}, "decision": "keep"}); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("il responsabile conferma il proprio incarico: %d %s", r.status, r.body)
	}
	other := findItem(all, "unit_assignment", "bruno", "")["id"].(string)
	if r := capo1.doRaw("POST", "/api/v1/access-reviews/"+ref+"/decide", map[string]any{"ids": []string{other}, "decision": "keep"}); r.status != http.StatusForbidden {
		t.Fatalf("il responsabile decide un incarico di un altro reparto: %d %s", r.status, r.body)
	}

	// «Togli» revoca davvero: la richiesta successiva della persona è rifiutata.
	annaItem := mine[0]["id"].(string)
	capo1.do("POST", "/api/v1/access-reviews/"+ref+"/decide", map[string]any{"ids": []string{annaItem}, "decision": "revoke"}, http.StatusUnprocessableEntity)
	res := capo1.do("POST", "/api/v1/access-reviews/"+ref+"/decide", map[string]any{"ids": []string{annaItem}, "decision": "revoke", "note": "Non lavora più qui"}, http.StatusOK)
	if cObj(res["outcomes"])["applied"] != float64(1) {
		t.Fatalf("esito della revoca: %s", jsonString(res))
	}
	anna.do("GET", "/api/v1/elements/"+story1, nil, http.StatusNotFound)
	var revoked int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from role_assignments where tenant_id = $1 and revoked_at is not null and revoke_reason = 'Non lavora più qui' and revoked_by = $2`,
		e.tenantID, capo1.member).Scan(&revoked); err != nil || revoked != 1 {
		t.Fatalf("incarico revocato nella storia: %d (%v)", revoked, err)
	}
	capo2.do("POST", "/api/v1/access-reviews/"+ref+"/decide", map[string]any{"ids": []string{other}, "decision": "keep"}, http.StatusOK)

	// Alla chiusura l'esito diventa evidenza, con tutte le voci della parte nuova.
	c = e.admin.do("POST", "/api/v1/access-reviews/"+ref+"/close", nil, http.StatusOK)
	if len(cList(c["evidence"])) != 1 || cObj(c["counts"])["total"] != float64(len(all)) || cObj(c["counts"])["revoke"] != float64(1) {
		t.Fatalf("evidenza alla chiusura: %s", jsonString(c))
	}
}
