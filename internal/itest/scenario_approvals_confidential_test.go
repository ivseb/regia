//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/platform/tenant"
)

// Progetto riservato nato da una richiesta: il team coinvolto su una parte, condivisa con la sua unità, vede la
// parte e ciò che contiene ma non la richiesta né il progetto; chi riceve un documento da firmare non apre per
// questo lo spazio dei documenti né le fonti di una Discovery.
func TestScenarioConfidentialProjectPartSharedWithTeam(t *testing.T) {
	e := newTodoEnv(t)
	u := e.users
	admin := u["admin"]
	ctx := context.Background()

	dept := admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto sinistri", "kind": "department"}, http.StatusCreated)["id"].(string)
	team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Liquidazioni", "parent_id": dept}, http.StatusCreated)["id"].(string)
	worker := e.addPerson("piera", tenant.MemberInput{})
	if _, err := testDB.Owner.Exec(ctx, `insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)`, e.ten.TenantID, team, worker.member); err != nil {
		t.Fatal(err)
	}

	// Richiesta riservata, approvata dallo sponsor; da lei nasce il progetto, che resta riservato.
	req := e.toPrioritization("Fusione riservata")
	budgetApprovato(t, req)
	admin.do("PUT", "/api/v1/elements/"+req+"/confidential", map[string]any{"on": true,
		"members": []string{u["dm1"].member, u["spo"].member, u["req"].member}}, http.StatusOK)
	e.move("dm1", req, "Approvazione", "")
	for _, s := range u["spo"].do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if step := s.(map[string]any); step["element_id"] == req {
			u["spo"].do("POST", "/api/v1/approvals/steps/"+step["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
		}
	}
	pk := admin.do("GET", "/api/v1/demand/requests/"+req+"/project", nil, http.StatusOK)["project"].(map[string]any)["key"].(string)
	wp := func(title string) string {
		return admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": title, "delivery_mode": "agile",
			"team_id": team, "estimate_effort_days": 8}, http.StatusCreated)["key"].(string)
	}
	part, beside := wp("Calcolo dei rimborsi"), wp("Accordo con la controparte")

	// Prima della condivisione il team non vede niente.
	for _, k := range []string{req, pk, part, beside} {
		worker.do("GET", "/api/v1/elements/"+k, nil, http.StatusNotFound)
	}
	admin.do("PUT", "/api/v1/elements/"+part+"/shares/"+team, map[string]any{"level": "read", "reason": "Liquidazioni calcola i rimborsi"}, http.StatusNoContent)
	worker.do("GET", "/api/v1/elements/"+part, nil, http.StatusOK)
	for _, k := range []string{req, pk, beside} {
		worker.do("GET", "/api/v1/elements/"+k, nil, http.StatusNotFound)
	}

	// Un documento controllato assegnato in firma alla persona del team: legge solo la versione da firmare. Non
	// si apre lo spazio dei documenti né le fonti di una Discovery.
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	doc := admin.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Procedura dei rimborsi", "template": "policy"}, http.StatusCreated)["page"].(map[string]any)
	other := admin.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Procedura interna"}, http.StatusCreated)["page"].(map[string]any)
	dk, ok := doc["key"].(string), other["key"].(string)
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true}}, http.StatusOK)
	const dsc = "/api/v1/discovery"
	call := func(who *user, url string, rev int, action string, body map[string]any, want int) map[string]any {
		body["action"], body["rev"], body["tenant"] = action, rev, e.ten.TenantID
		return who.do("POST", url, body, want)
	}
	call(admin, dsc, 0, "grant", map[string]any{"member": u["dm2"].member}, http.StatusOK)
	did := call(u["dm2"], dsc, 0, "create", map[string]any{"title": "Visione", "text": "Obiettivo"}, http.StatusOK)["id"].(string)
	call(u["dm2"], dsc+"/"+did, 1, "source", map[string]any{"kind": "minutes", "title": "Verbale", "text": "Prova", "consent": true}, http.StatusOK)

	admin.do("PUT", "/api/v1/kb/pages/"+dk+"/control", map[string]any{"controlled": true, "review_months": 12,
		"reviewers": []string{worker.member}, "approvers": []string{u["spo"].member}}, http.StatusOK)
	admin.do("PUT", "/api/v1/kb/pages/"+dk, map[string]any{"body": "# Rimborsi\n\nCome si calcolano.", "base_version": int(doc["version"].(float64)), "note": "bozza"}, http.StatusOK)
	admin.do("POST", "/api/v1/elements/"+doc["id"].(string)+"/transitions", map[string]any{"to": "In revisione"}, http.StatusOK)
	var step string
	for _, it := range worker.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["element_key"] == dk {
			step = m["step_id"].(string)
		}
	}
	if step == "" {
		t.Fatal("la persona del team non ha il documento da firmare")
	}
	worker.do("GET", "/api/v1/approvals/steps/"+step+"/signature", nil, http.StatusOK)
	for _, k := range []string{dk, ok} {
		if code, _, _ := worker.get("/api/v1/kb/pages/" + k); code != http.StatusNotFound && code != http.StatusForbidden {
			t.Fatalf("la pagina %s non si deve leggere: %d", k, code)
		}
	}
	worker.do("GET", dsc+"/"+did, nil, http.StatusNotFound)
	// Anche la parte condivisa e la riservatezza del resto restano come prima.
	worker.do("GET", "/api/v1/elements/"+part, nil, http.StatusOK)
	worker.do("GET", "/api/v1/elements/"+pk, nil, http.StatusNotFound)
}
