//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/platform/tenant"
)

// Un progetto chiuso o annullato non chiede più niente: i documenti ancora da scrivere escono dal portale di chi li
// deve scrivere, quelli già scritti restano leggibili. Se il progetto si riapre, tornano.
func TestProgettoAnnullatoNonChiedeDocumenti(t *testing.T) {
	e := newDafareEnv(t)
	admin, pm, spo := e.users["admin"], e.users["pm"], e.users["spo"]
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
			{"key": "note_business", "name": "Note del business", "condition": "dimensione_progetto: Media", "phase": "Analisi",
				"author_role": "business_owner", "template": "verbale"},
			{"key": "piano_test", "name": "Piano dei test", "condition": "dimensione_progetto: Media", "phase": "Analisi",
				"author_role": "project_manager", "template": "verbale"},
		},
	}, http.StatusOK)
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Disdetta online", "template": "mixed"}, http.StatusCreated)
	pk, pid := pj["key"].(string), pj["id"].(string)
	for role, who := range map[string]*user{"project_manager": pm, "business_owner": biz, "sponsor": spo} {
		admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/"+role, map[string]any{"reason": "prova", "member_id": who.member}, http.StatusOK)
	}
	el := admin.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK)["element"].(map[string]any)
	fase := el["state"].(string)
	admin.do("PATCH", "/api/v1/elements/"+pid, map[string]any{"version": el["version"], "fields": map[string]any{"dimensione_progetto": "Media"}}, http.StatusOK)

	docs := func() map[string]string {
		out := map[string]string{}
		for _, it := range biz.do("GET", "/api/v1/portal/documents", nil, http.StatusOK)["items"].([]any) {
			m := it.(map[string]any)
			out[m["name"].(string)] = m["status"].(string)
		}
		return out
	}
	// I documenti da scrivere tra il lavoro di chi li deve scrivere («Da fare», «Il mio lavoro»).
	work := func() int {
		n := 0
		for _, it := range pm.do("GET", "/api/v1/work/me", nil, http.StatusOK)["items"].([]any) {
			if m := it.(map[string]any); m["type"] == "page" {
				n++
			}
		}
		return n
	}
	if work() != 1 {
		t.Fatalf("progetto aperto: il documento da scrivere è lavoro del project manager: %d", work())
	}
	var key string
	for _, it := range admin.do("GET", "/api/v1/projects/"+pk+"/document-plan", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["row_key"] == "requisiti_business" {
			key = m["page_key"].(string)
		}
	}
	base := "/api/v1/portal/documents/"
	biz.do("POST", base+key+"/lock", nil, http.StatusOK)
	biz.do("PUT", base+key, map[string]any{"body": "# Requisiti di business\n\n- Disdetta in tre passi", "note": "Prima stesura", "base_version": 1}, http.StatusOK)
	biz.do("DELETE", base+key+"/lock", nil, http.StatusNoContent)
	biz.do("POST", base+key+"/review", map[string]any{"comment": "Pronti per la revisione"}, http.StatusOK)
	if d := docs(); len(d) != 2 || d["Requisiti di business"] != "delivered" || d["Note del business"] != "pending" {
		t.Fatalf("progetto aperto: uno scritto e uno da scrivere: %v", d)
	}

	// Annullato: resta solo quello già scritto, che si legge ancora.
	e.move("admin", pid, "Annullato", "Non serve più")
	if d := docs(); len(d) != 1 || d["Requisiti di business"] != "delivered" {
		t.Fatalf("progetto annullato: resta solo il documento già scritto: %v", d)
	}
	biz.do("GET", base+key, nil, http.StatusOK)
	if work() != 0 {
		t.Fatalf("progetto annullato: il documento da scrivere non è più lavoro di nessuno: %d", work())
	}

	// Riaperto: il documento da scrivere torna.
	admin.do("POST", "/api/v1/elements/"+pk+"/correct-phase", map[string]any{"to": fase, "reason": "Annullato per errore"}, http.StatusOK)
	if d := docs(); len(d) != 2 || d["Note del business"] != "pending" {
		t.Fatalf("progetto riaperto: il documento da scrivere torna: %v", d)
	}
	if work() != 1 {
		t.Fatalf("progetto riaperto: il documento torna tra il lavoro del project manager: %d", work())
	}
}
