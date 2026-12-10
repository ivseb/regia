package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// L9 e L8 della verifica di usabilità: chi aspetta la firma di un documento controllato sa chi la aspetta, da
// quando, può sollecitare (e il sollecito dice a chi è andato), scalare il passo a un'altra persona e ritirare
// la richiesta; in «Da fare» c'è «In attesa di altri» con le firme chieste da lui.
func TestFirmaInAttesaDocumento(t *testing.T) {
	e := newDafareEnv(t)
	admin, pm, spo, altro, anna := e.users["admin"], e.users["pm"], e.users["spo"], e.users["altro"], e.users["anna"]
	if _, err := tenant.AddMember(context.Background(), needDB(t), tenant.MemberInput{TenantSlug: e.slug, Email: "biz@" + e.slug + ".test",
		Name: "Bea Business", Password: testPassword, MemberType: "requester", Roles: []string{"requester"}}); err != nil {
		t.Fatal(err)
	}
	biz := login(t, e.srv.URL, "biz@"+e.slug+".test", testPassword)

	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documenti dei progetti"}, http.StatusCreated)
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "dimensione_progetto", "name": "Dimensione", "data_type": "enum",
		"options": []map[string]any{{"name": "Media"}, {"name": "Grande"}}}, http.StatusCreated)
	admin.do("PUT", "/api/v1/fields/dimensione_progetto/types/project", map[string]any{}, http.StatusOK)
	admin.do("PUT", "/api/v1/projects/document-plan", map[string]any{
		"settings": map[string]any{"space_key": "DOC", "gate_mode": "block"},
		"rows": []map[string]any{
			{"key": "requisiti_business", "name": "Requisiti di business", "condition": "dimensione_progetto: Media", "phase": "Analisi",
				"author_role": "business_owner", "reviewer_role": "project_manager", "approver_role": "sponsor", "template": "policy"},
		},
	}, http.StatusOK)
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Disdetta online", "template": "mixed"}, http.StatusCreated)
	pk := pj["key"].(string)
	for role, who := range map[string]*user{"project_manager": pm, "business_owner": biz, "sponsor": spo} {
		admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/"+role, map[string]any{"reason": "prova", "member_id": who.member}, http.StatusOK)
	}
	el := admin.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK)["element"].(map[string]any)
	admin.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "fields": map[string]any{"dimensione_progetto": "Media"}}, http.StatusOK)
	planItem := func() map[string]any {
		for _, it := range admin.do("GET", "/api/v1/projects/"+pk+"/document-plan", nil, http.StatusOK)["items"].([]any) {
			if m := it.(map[string]any); m["row_key"] == "requisiti_business" {
				return m
			}
		}
		t.Fatal("documento del piano mancante")
		return nil
	}
	key := planItem()["page_key"].(string)
	base := "/api/v1/portal/documents/"
	biz.do("PUT", base+key, map[string]any{"body": "# Requisiti\n\n- Disdetta in tre passi", "note": "Prima stesura", "base_version": 1}, http.StatusOK)
	biz.do("POST", base+key+"/review", map[string]any{"comment": "Pronti"}, http.StatusOK)

	// Prima della firma di nessuno: chi aspetta chi. L'amministratore vede il passo del PM e quello dello sponsor.
	approvals := func(u *user) map[string]any {
		return u.do("GET", "/api/v1/kb/pages/"+key, nil, http.StatusOK)["approvals"].([]any)[0].(map[string]any)
	}
	ar := approvals(admin)
	reqID := ar["id"].(string)
	if ar["status"] != "pending" || ar["requested_by"] != "Bea Business" || ar["requested_at"] == nil || len(ar["steps"].([]any)) != 2 {
		t.Fatalf("richiesta in revisione: %s", jsonString(ar))
	}
	steps := ar["steps"].([]any)
	stepSpo := steps[1].(map[string]any)
	if !strings.Contains(stepSpo["approver"].(string), "Spo") || stepSpo["can_reassign"] != true {
		t.Fatalf("passo dello sponsor, chi e «Scala a…» per chi amministra: %s", jsonString(stepSpo))
	}
	if r := approvals(pm); r["can_remind"] != true || r["can_withdraw"] != false || r["steps"].([]any)[1].(map[string]any)["can_reassign"] == true {
		t.Fatalf("il PM sollecita ma non ritira né scala: %s", jsonString(r))
	}

	// Il PM del progetto (non chi ha chiesto, non chi decide) approva il suo passo; ora aspetta lo sponsor.
	inboxStep := func(u *user) string {
		for _, x := range u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if x.(map[string]any)["element_key"] == key {
				return x.(map[string]any)["step_id"].(string)
			}
		}
		return ""
	}
	pm.do("POST", "/api/v1/approvals/steps/"+inboxStep(pm)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)

	// «In attesa di altri» di chi ha chiesto: il documento, chi lo aspetta, da quando; non conta tra le cose da fare.
	td := biz.do("GET", "/api/v1/todo", nil, http.StatusOK)
	waiting := td["waiting"].([]any)
	if len(waiting) != 1 || num(td["counts"].(map[string]any)["waiting"]) != 1 {
		t.Fatalf("in attesa di altri: %s", jsonString(td["waiting"]))
	}
	w := waiting[0].(map[string]any)
	if w["kind"] != "waiting_approval" || w["id"] != reqID || w["key"] != key || w["assignee"] != "Spo" || w["since"] == nil || w["note"] != "kb_document" {
		t.Fatalf("voce in attesa: %s", jsonString(w))
	}
	if n := len(pm.do("GET", "/api/v1/todo", nil, http.StatusOK)["waiting"].([]any)); n != 0 {
		t.Fatalf("il PM non ha chiesto la firma: %d", n)
	}

	// Sollecito: chi non c'entra no; il PM sì, e il sollecito dice a chi è andato; poi una volta al giorno.
	path := "/api/v1/approvals/requests/" + reqID + "/remind"
	altro.do("POST", path, nil, http.StatusForbidden)
	got := pm.do("POST", path, nil, http.StatusOK)
	if to := got["to"].([]any); len(to) != 1 || to[0] != "Spo" {
		t.Fatalf("a chi è andato il sollecito: %v", got)
	}
	if r := biz.do("POST", path, nil, http.StatusUnprocessableEntity); r["code"] != "validation.approval.reminded_recently" {
		t.Fatalf("chi ha chiesto non legge lo spazio ma sollecita (e vale il limite giornaliero): %v", r)
	}
	if ar = approvals(admin); ar["reminded_at"] == nil {
		t.Fatalf("ultimo sollecito: %s", jsonString(ar))
	}
	// Dal portale l'autrice vede i comandi.
	pg := biz.do("GET", base+key, nil, http.StatusOK)
	lr := pg["last_review"].(map[string]any)
	if lr["id"] != reqID || lr["can_remind"] != true || lr["can_withdraw"] != true || lr["reminded_at"] == nil {
		t.Fatalf("l'autrice sollecita e ritira dal portale: %s", jsonString(lr))
	}

	// «Scala a…»: chi amministra sposta il passo su un'altra persona; il PM e chi non c'entra no.
	body := map[string]any{"member_id": anna.member, "reason": "Lo sponsor è in ferie fino a gennaio"}
	pm.do("POST", "/api/v1/approvals/steps/"+stepSpo["id"].(string)+"/reassign", body, http.StatusForbidden)
	admin.do("POST", "/api/v1/approvals/steps/"+stepSpo["id"].(string)+"/reassign", body, http.StatusNoContent)
	if ar = approvals(admin); !strings.Contains(ar["steps"].([]any)[1].(map[string]any)["approver"].(string), "Anna") {
		t.Fatalf("passo scalato: %s", jsonString(ar))
	}

	// Ritiro: il PM no, chi ha chiesto sì; il documento torna in bozza e si può correggere.
	pm.do("POST", "/api/v1/approvals/requests/"+reqID+"/withdraw", map[string]any{"reason": "no"}, http.StatusForbidden)
	biz.do("POST", "/api/v1/approvals/requests/"+reqID+"/withdraw", map[string]any{"reason": ""}, http.StatusUnprocessableEntity)
	biz.do("POST", "/api/v1/approvals/requests/"+reqID+"/withdraw", map[string]any{"reason": "Manca un caso: lo correggo e rimando"}, http.StatusNoContent)
	pg = biz.do("GET", base+key, nil, http.StatusOK)
	if pg["doc"].(map[string]any)["state"] != "Bozza" || pg["can_edit"] != true || pg["can_send"] != true {
		t.Fatalf("ritirata la revisione il documento torna in bozza: %s", jsonString(pg))
	}
	if n := len(biz.do("GET", "/api/v1/todo", nil, http.StatusOK)["waiting"].([]any)); n != 0 {
		t.Fatalf("ritirata non aspetta più nessuno: %d", n)
	}
	if s := planItem()["status"]; s == "accepted" || s == "delivered" {
		t.Fatalf("il documento del piano torna da scrivere: %v", s)
	}
	// Si può rimandare in revisione dopo il ritiro.
	biz.do("POST", base+key+"/review", map[string]any{}, http.StatusOK)
}
