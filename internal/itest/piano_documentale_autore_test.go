package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// Autore dal portale (esito dell'ondata 6 §5): la referente di business, con il solo ruolo «Richiedente», è l'autrice
// dei requisiti di business secondo il piano documentale. Non legge lo spazio dei documenti, ma scrive la sola pagina
// del suo documento dal portale: la legge, prende il blocco dell'editor, salva le versioni e la manda in revisione.
// Chi non è autore non la vede; respinta, torna a lei con la nota; approvata, il documento del piano è a posto.
func TestAutoreDalPortale(t *testing.T) {
	e := newDafareEnv(t)
	admin, pm, spo, altro := e.users["admin"], e.users["pm"], e.users["spo"], e.users["altro"]
	if _, err := tenant.AddMember(context.Background(), needDB(t), tenant.MemberInput{TenantSlug: e.slug, Email: "biz@" + e.slug + ".test",
		Name: "Bea Business", Password: testPassword, MemberType: "requester", Roles: []string{"requester"}}); err != nil {
		t.Fatal(err)
	}
	biz := login(t, e.srv.URL, "biz@"+e.slug+".test", testPassword)

	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documenti dei progetti"}, http.StatusCreated)
	altra := admin.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Procedura riservata"}, http.StatusCreated)["page"].(map[string]any)
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "dimensione_progetto", "name": "Dimensione", "data_type": "enum",
		"options": []map[string]any{{"name": "Media"}, {"name": "Grande"}}}, http.StatusCreated)
	admin.do("PUT", "/api/v1/fields/dimensione_progetto/types/project", map[string]any{}, http.StatusOK)
	admin.do("PUT", "/api/v1/projects/document-plan", map[string]any{
		"settings": map[string]any{"space_key": "DOC", "gate_mode": "block"},
		"rows": []map[string]any{
			{"key": "requisiti_business", "name": "Requisiti di business", "condition": "dimensione_progetto: Media", "phase": "Analisi",
				"author_role": "business_owner", "reviewer_role": "project_manager", "approver_role": "sponsor", "template": "policy"},
			{"key": "note_business", "name": "Note del business", "condition": "dimensione_progetto: Media", "phase": "Analisi",
				"author_role": "business_owner", "template": "verbale"},
		},
	}, http.StatusOK)
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Disdetta online", "template": "mixed"}, http.StatusCreated)
	pk := pj["key"].(string)
	for role, who := range map[string]*user{"project_manager": pm, "business_owner": biz, "sponsor": spo} {
		admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/"+role, map[string]any{"reason": "prova", "member_id": who.member}, http.StatusOK)
	}
	el := admin.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK)["element"].(map[string]any)
	admin.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "fields": map[string]any{"dimensione_progetto": "Media"}}, http.StatusOK)
	items := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, it := range admin.do("GET", "/api/v1/projects/"+pk+"/document-plan", nil, http.StatusOK)["items"].([]any) {
			m := it.(map[string]any)
			out[m["row_key"].(string)] = m
		}
		return out
	}
	doc := items()["requisiti_business"]
	if doc == nil || doc["author"] != "Bea Business" {
		t.Fatalf("documento dei requisiti di business con l'autrice: %v", doc)
	}
	key := doc["page_key"].(string)
	base := "/api/v1/portal/documents/"

	// --- Non legge lo spazio né la pagina dalla Knowledge, ma la trova nel portale ------------------------
	for _, path := range []string{"/api/v1/kb/pages/" + key, "/api/v1/kb/pages/" + altra["key"].(string), "/api/v1/kb/spaces/DOC"} {
		if code, _, _ := biz.get(path); code != http.StatusNotFound && code != http.StatusForbidden {
			t.Fatalf("%s non si deve leggere dalla Knowledge: %d", path, code)
		}
	}
	list := biz.do("GET", "/api/v1/portal/documents", nil, http.StatusOK)["items"].([]any)
	if len(list) != 2 {
		t.Fatalf("i due documenti di cui è autrice: %v", list)
	}
	first := list[0].(map[string]any)
	if first["project"].(map[string]any)["key"] != pk || first["status"] != "pending" || first["phase"] != "Analisi" {
		t.Fatalf("voce dell'elenco: %v", first)
	}
	pg := biz.do("GET", base+key, nil, http.StatusOK)
	if pg["can_edit"] != true || pg["can_send"] != true || pg["doc"].(map[string]any)["name"] != "Requisiti di business" ||
		len(pg["doc"].(map[string]any)["approvers"].([]any)) != 1 || pg["body"] == "" {
		t.Fatalf("pagina dell'autrice: %s", jsonString(pg))
	}
	// Le altre pagine e chi non è autore: 404 (l'esistenza non si rivela).
	biz.do("GET", base+altra["key"].(string), nil, http.StatusNotFound)
	altro.do("GET", base+key, nil, http.StatusNotFound)
	pm.do("PUT", base+key, map[string]any{"body": "x", "base_version": 1}, http.StatusNotFound)
	pm.do("POST", base+key+"/review", map[string]any{}, http.StatusNotFound)
	if n := len(altro.do("GET", "/api/v1/portal/documents", nil, http.StatusOK)["items"].([]any)); n != 0 {
		t.Fatalf("chi non è autore non ha documenti da scrivere: %d", n)
	}

	// --- Prima di scrivere non si manda in revisione ----------------------------------------------------
	r := biz.do("POST", base+key+"/review", map[string]any{}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.pianodoc.author_no_version" {
		t.Fatalf("senza una versione scritta: %v", r)
	}

	// --- Blocco dell'editor: chi lo tiene, e il salvataggio di chi non lo tiene --------------------------
	lk := biz.do("POST", base+key+"/lock", nil, http.StatusOK)
	if lk["taken"] != true || lk["lock"].(map[string]any)["name"] != "Bea Business" {
		t.Fatalf("blocco preso: %v", lk)
	}
	if l := admin.do("GET", "/api/v1/kb/pages/"+key, nil, http.StatusOK)["lock"]; l == nil || l.(map[string]any)["name"] != "Bea Business" {
		t.Fatalf("chi lavora nella Knowledge vede che la referente sta scrivendo: %v", l)
	}
	admin.do("PUT", "/api/v1/kb/pages/"+key, map[string]any{"body": "intruso", "base_version": 1}, http.StatusConflict)
	pg = biz.do("PUT", base+key, map[string]any{"body": "# Requisiti di business\n\n- Disdetta in tre passi\n- Ricevuta via mail", "note": "Prima stesura", "base_version": 1}, http.StatusOK)
	if pg["doc"].(map[string]any)["version"].(float64) != 2 || !strings.Contains(pg["body"].(string), "Disdetta in tre passi") {
		t.Fatalf("versione salvata: %s", jsonString(pg))
	}
	biz.do("PUT", base+key, map[string]any{"body": "vecchia", "base_version": 1}, http.StatusConflict) // versione di partenza superata
	biz.do("DELETE", base+key+"/lock", nil, http.StatusNoContent)
	vs := admin.do("GET", "/api/v1/kb/pages/"+key+"/versions", nil, http.StatusOK)["items"].([]any)
	if v := vs[0].(map[string]any); v["version"].(float64) != 2 || v["author"] != "Bea Business" || v["note"] != "Prima stesura" {
		t.Fatalf("la versione è della referente: %v", v)
	}

	// --- In revisione: non si modifica; il PM rivede, lo sponsor respinge con la nota ---------------------
	pg = biz.do("POST", base+key+"/review", map[string]any{"comment": "Pronti per la revisione"}, http.StatusOK)
	if pg["doc"].(map[string]any)["state"] != "In revisione" || pg["can_edit"] != false || pg["can_send"] != false {
		t.Fatalf("in revisione: %s", jsonString(pg))
	}
	if s := items()["requisiti_business"]["status"]; s != "delivered" {
		t.Fatalf("in revisione il deliverable è consegnato: %v", s)
	}
	r = biz.do("PUT", base+key, map[string]any{"body": "altro", "base_version": 2}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.knowledge.page_in_review" {
		t.Fatalf("in revisione non si scrive: %v", r)
	}
	stepFor := func(u *user) string {
		for _, x := range u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if x.(map[string]any)["element_key"] == key {
				return x.(map[string]any)["step_id"].(string)
			}
		}
		return ""
	}
	if stepFor(biz) != "" {
		t.Fatal("chi invia non decide")
	}
	pm.do("POST", "/api/v1/approvals/steps/"+stepFor(pm)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	spo.do("POST", "/api/v1/approvals/steps/"+stepFor(spo)+"/decision", map[string]any{"decision": "rejected", "comment": "Manca il caso del cliente moroso"}, http.StatusNoContent)
	pg = biz.do("GET", base+key, nil, http.StatusOK)
	lr, _ := pg["last_review"].(map[string]any)
	if pg["doc"].(map[string]any)["state"] != "Bozza" || pg["can_edit"] != true || lr == nil || !strings.Contains(jsonString(lr), "cliente moroso") {
		t.Fatalf("respinto torna in bozza con la nota: %s", jsonString(pg))
	}

	// --- Corretto e rimandato: approvato, il documento del piano è a posto -------------------------------
	biz.do("PUT", base+key, map[string]any{"body": "# Requisiti di business\n\n- Disdetta in tre passi\n- Cliente moroso: avviso", "note": "Caso del moroso", "base_version": 2}, http.StatusOK)
	biz.do("POST", base+key+"/review", map[string]any{}, http.StatusOK)
	pm.do("POST", "/api/v1/approvals/steps/"+stepFor(pm)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	spo.do("POST", "/api/v1/approvals/steps/"+stepFor(spo)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	if s := items()["requisiti_business"]["status"]; s != "accepted" {
		t.Fatalf("approvato il documento è accettato: %v", s)
	}
	pg = biz.do("GET", base+key, nil, http.StatusOK)
	if pg["doc"].(map[string]any)["state"] != "Approvata" || pg["doc"].(map[string]any)["approved_version"].(float64) != 3 {
		t.Fatalf("approvata: %s", jsonString(pg))
	}

	// --- Documento senza approvatori: lo completa dal portale ---------------------------------------------
	note := items()["note_business"]["page_key"].(string)
	r = biz.do("POST", base+note+"/review", map[string]any{}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.pianodoc.author_no_review" {
		t.Fatalf("senza approvatori non va in revisione: %v", r)
	}
	biz.do("POST", base+note+"/complete", nil, http.StatusUnprocessableEntity) // nessuna versione scritta
	np := biz.do("GET", base+note, nil, http.StatusOK)
	biz.do("PUT", base+note, map[string]any{"body": "Note: nessun vincolo di calendario.", "base_version": np["doc"].(map[string]any)["version"]}, http.StatusOK)
	biz.do("POST", base+note+"/complete", nil, http.StatusOK)
	if s := items()["note_business"]["status"]; s != "accepted" {
		t.Fatalf("completato dall'autrice: %v", s)
	}

	// Chi amministra l'organizzazione passa (regola dell'amministratore), ma non ha documenti suoi.
	admin.do("GET", base+key, nil, http.StatusOK)
}
