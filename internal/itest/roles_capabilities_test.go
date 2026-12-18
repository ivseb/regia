//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Le capacità del ruolo al posto della chiave (mossa 2): un ruolo creato dall'organizzazione che dichiara
// «pianifica» pianifica il progetto senza chiamarsi project_manager; «uno solo» rifiuta il secondo titolare
// come lo sponsor; «chi lo nomina» ferma chi non è tra i nominatori e lascia passare l'amministratore; i
// ruoli di partenza si comportano come prima.
func TestRolesCapabilities(t *testing.T) {
	e := newRolesEnv(t, "rcap")
	u := e.users
	admin := u["admin"]
	caps := func(id string, c map[string]any) {
		t.Helper()
		admin.do("PUT", "/api/v1/admin/stakeholder-roles/"+id+"/capabilities", c, http.StatusNoContent)
	}
	roleID := func(key string) (string, map[string]any) {
		t.Helper()
		for _, r := range admin.do("GET", "/api/v1/admin/stakeholder-roles", nil, http.StatusOK)["items"].([]any) {
			if m := r.(map[string]any); m["key"] == key {
				return m["id"].(string), m["capabilities"].(map[string]any)
			}
		}
		t.Fatalf("ruolo %s mancante", key)
		return "", nil
	}

	// --- I ruoli di partenza dichiarano ciò che il codice faceva con le chiavi fisse. ---
	_, pmCaps := roleID("project_manager")
	if pmCaps["plans"] != true || pmCaps["single"] != true || pmCaps["creates_project"] != true || pmCaps["edits_demand"] == true {
		t.Fatalf("project_manager: %v", pmCaps)
	}
	if _, c := roleID("pmo"); c["plans"] != true || c["edits_demand"] != true || c["single"] == true {
		t.Fatalf("pmo: %v", c)
	}
	if _, c := roleID("sponsor"); c["single"] != true || c["plans"] == true {
		t.Fatalf("sponsor: %v", c)
	}
	if _, c := roleID("area_pm"); c["single"] == true || len(c["appointed_by"].([]any)) != 1 || c["appointed_by"].([]any)[0] != "team_lead" {
		t.Fatalf("area_pm: %v", c)
	}

	// --- Pianifica: un ruolo nuovo con «plans». ---
	admin.do("POST", "/api/v1/admin/stakeholder-roles", map[string]any{"key": "capo_piano", "name": "Capo piano"}, http.StatusCreated)
	headID, _ := roleID("capo_piano")
	pr := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto con ruolo nuovo", "template": "mixed"}, http.StatusCreated)
	pk := pr["key"].(string)
	addItem := func(who *user, title string) rawResp {
		return who.doRaw("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": title, "delivery_mode": "waterfall"})
	}
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/capo_piano", map[string]any{"member_id": u["altro"].member}, http.StatusOK)
	// Il ruolo c'è ma non dichiara niente: non pianifica.
	if r := addItem(u["altro"], "Senza capacità"); r.status < 400 {
		t.Fatalf("senza capacità non si pianifica: %d %s", r.status, r.body)
	}
	caps(headID, map[string]any{"plans": true})
	addItem(u["altro"], "Con la capacità").expect(t, http.StatusCreated)
	caps(headID, map[string]any{"plans": false})
	if r := addItem(u["altro"], "Tolta la capacità"); r.status < 400 {
		t.Fatalf("tolta la capacità non si pianifica più: %d", r.status)
	}
	// Il project manager di partenza pianifica come prima.
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"member_id": u["pm"].member, "reason": "Passa il testimone"}, http.StatusOK)
	addItem(u["pm"], "Come il project manager").expect(t, http.StatusCreated)

	// --- Uno solo: un ruolo nuovo con «single» sostituisce, come lo sponsor. ---
	admin.do("POST", "/api/v1/admin/stakeholder-roles", map[string]any{"key": "garante_unico", "name": "Garante unico"}, http.StatusCreated)
	admin.do("POST", "/api/v1/admin/stakeholder-roles", map[string]any{"key": "garante_molti", "name": "Garante multiplo"}, http.StatusCreated)
	uniID, _ := roleID("garante_unico")
	caps(uniID, map[string]any{"single": true})
	br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta per i ruoli unici", "sponsor_id": u["sponsor"].member}, http.StatusCreated)
	base := "/api/v1/elements/" + br["key"].(string)
	slot := slotOf(admin.do("PUT", base+"/stakeholders/garante_unico", map[string]any{"member_id": u["pm"].member}, http.StatusOK), "garante_unico")
	if slot == nil || slot["single"] != true {
		t.Fatalf("lo slot dice che è unico: %v", slot)
	}
	r := admin.do("PUT", base+"/stakeholders/garante_unico", map[string]any{"member_id": u["altro"].member}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.stakeholder_reason" {
		t.Fatalf("il secondo titolare sostituisce il primo e chiede il perché: %v", r)
	}
	out := admin.do("PUT", base+"/stakeholders/garante_unico", map[string]any{"member_id": u["altro"].member, "reason": "Cambio di titolare"}, http.StatusOK)
	if h := holders(out, "garante_unico"); len(h) != 1 || h[0] != u["altro"].member {
		t.Fatalf("garante_unico: %v", h)
	}
	// Senza «single» i titolari si sommano.
	admin.do("PUT", base+"/stakeholders/garante_molti", map[string]any{"member_id": u["pm"].member}, http.StatusOK)
	out = admin.do("PUT", base+"/stakeholders/garante_molti", map[string]any{"member_id": u["altro"].member}, http.StatusOK)
	if h := holders(out, "garante_molti"); len(h) != 2 {
		t.Fatalf("garante_molti: %v", h)
	}
	// Lo sponsor resta unico come prima.
	admin.do("PUT", base+"/stakeholders/sponsor", map[string]any{"member_id": u["pm"].member}, http.StatusUnprocessableEntity)

	// --- Chi lo nomina. ---
	admin.do("POST", "/api/v1/admin/stakeholder-roles", map[string]any{"key": "nominato", "name": "Nominato"}, http.StatusCreated)
	nomID, _ := roleID("nominato")
	caps(nomID, map[string]any{"appointed_by": []string{"sponsor", "body:steering"}, "appoint_by": "Pianificazione"})
	if _, c := roleID("nominato"); c["appoint_by"] != "Pianificazione" {
		t.Fatalf("appoint_by salvato: %v", c)
	}
	// Chi è solo il demand manager non lo nomina.
	r = u["dm"].do("PUT", base+"/stakeholders/nominato", map[string]any{"member_id": u["altro"].member}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.stakeholders.not_appointer" {
		t.Fatalf("dm: %v", r)
	}
	// Lo sponsor della richiesta sì, anche senza poter scrivere l'elemento.
	u["sponsor"].do("PUT", base+"/stakeholders/nominato", map[string]any{"member_id": u["altro"].member}, http.StatusOK)
	// L'amministratore passa sempre.
	admin.do("PUT", base+"/stakeholders/nominato", map[string]any{"member_id": u["editor"].member}, http.StatusOK)
	// Togliere il ruolo segue la stessa regola.
	r = u["dm"].do("DELETE", base+"/stakeholders/nominato?member_id="+u["editor"].member+"&reason=prova", nil, http.StatusUnprocessableEntity)
	if r["code"] != "validation.stakeholders.not_appointer" {
		t.Fatalf("dm toglie: %v", r)
	}
	// Un organo del tipo indicato: chi ne fa parte nomina.
	ctx := context.Background()
	d := needDB(t)
	var bodyID string
	if err := d.Owner.QueryRow(ctx, `insert into governance_bodies (tenant_id, name, kind) values ($1, 'Steering di prova', 'steering') returning id::text`, e.ten.TenantID).Scan(&bodyID); err != nil {
		t.Fatal(err)
	}
	u["pm"].do("PUT", base+"/stakeholders/nominato", map[string]any{"member_id": u["pm"].member}, http.StatusUnprocessableEntity)
	if _, err := d.Owner.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id) values ($1, $2, $3)`, e.ten.TenantID, bodyID, u["pm"].member); err != nil {
		t.Fatal(err)
	}
	u["pm"].do("PUT", base+"/stakeholders/nominato", map[string]any{"member_id": u["pm"].member}, http.StatusOK)

	// Le scelte non valide sono respinte.
	admin.do("PUT", "/api/v1/admin/stakeholder-roles/"+nomID+"/capabilities", map[string]any{"appointed_by": []string{"Non Valido"}}, http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/admin/stakeholder-roles/"+nomID+"/capabilities", map[string]any{"appointed_by": []string{"nominato"}}, http.StatusUnprocessableEntity)

	// --- Crea il progetto dalla richiesta e modifica la domanda: i ruoli di partenza come prima. ---
	// La colonna vuota riporta ai predefiniti della chiave nota (ripiego), non agli altri.
	if _, err := d.Owner.Exec(ctx, `update stakeholder_roles set capabilities = '{}' where tenant_id = $1 and key in ('pmo', 'capo_piano')`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	if _, c := roleID("pmo"); c["plans"] != true || c["edits_demand"] != true {
		t.Fatalf("ripiego del pmo: %v", c)
	}
	if _, c := roleID("capo_piano"); c["plans"] == true {
		t.Fatalf("un ruolo nuovo senza dichiarazione non ha capacità: %v", c)
	}
}
