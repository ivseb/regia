//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// adviceArea legge una competenza dall'elenco.
func adviceArea(t *testing.T, u *user, key string) map[string]any {
	t.Helper()
	for _, raw := range u.do("GET", "/api/v1/review-config/areas", nil, http.StatusOK)["items"].([]any) {
		if a := raw.(map[string]any); a["key"] == key {
			return a
		}
	}
	t.Fatalf("competenza %q mancante", key)
	return nil
}

// Chi configura l'organizzazione non finisce al posto di uffici, comitati e gruppi: nascono vuoti.
func TestStartingModelNeverAppointsTheAdministrator(t *testing.T) {
	a := newBareEnv(t)
	a.admin.do("POST", startPath, map[string]any{"choice": "regulated", "finance": true}, 201)
	for name, query := range map[string]string{
		"responsabile di reparti": `select name from org_units where tenant_id=$1 and kind <> 'company' and manager_id is not null`,
		"presidente di comitati":  `select name from governance_bodies where tenant_id=$1 and chair_id is not null`,
		"membro di comitati":      `select body_id::text from governance_body_members where tenant_id=$1`,
		"membro di gruppi":        `select g.name from group_members m join groups g on g.tenant_id=m.tenant_id and g.id=m.group_id where m.tenant_id=$1 and g.system_kind is null`,
	} {
		if got := textRows(t, a.ten.TenantID, query); len(got) > 0 {
			t.Errorf("chi amministra è %s: %v", name, got)
		}
	}
	st := a.admin.do("GET", "/api/v1/setup", nil, 200)
	for _, key := range []string{"advice", "bodies"} {
		if setupStepOf(t, st, key)["done"] != false {
			t.Errorf("«Inizia da qui» non ricorda che manca: %s", key)
		}
	}
}

// Un parere che nessun reparto dà ancora si chiede lo stesso, avvisa chi amministra e passa al reparto appena lo si
// indica; se non serve, le sue valutazioni si spengono.
func TestAdviceAreaWaitsForItsUnit(t *testing.T) {
	a := newBareEnv(t)
	a.admin.do("POST", startPath, map[string]any{"choice": "regulated", "finance": true}, 201)
	other := a.createMember("secondo", "tenant_admin")
	lead := a.createMember("giulia", "editor")
	leadID := textRows(t, a.ten.TenantID, `select id::text from members where tenant_id=$1 and display_name='Giulia'`)[0]

	br := a.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuova area clienti", "sponsor_id": leadID}, 201)
	key := br["key"].(string)
	rv := a.admin.do("POST", "/api/v1/elements/"+key+"/reviews", map[string]any{"type": "preliminary_dpia"}, 201)["review"].(map[string]any)
	if rv["unassigned"] != true || rv["team_id"] != "" || rv["team"] == "" {
		t.Fatalf("il parere deve dire quale competenza aspetta: %v", rv)
	}
	if n := len(textRows(t, a.ten.TenantID, `select member_id::text from notifications where tenant_id=$1 and payload->>'event'='unassigned'`)); n == 0 {
		t.Fatal("nessuno sa che il parere non ha chi lo dà")
	}
	area := adviceArea(t, other, "privacy")
	if area["unit_id"] != "" || area["waiting"].(float64) != 1 {
		t.Fatalf("competenza in attesa: %v", area)
	}

	unit := a.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Ufficio legale", "kind": "department", "manager_id": leadID}, 201)["id"].(string)
	lead.do("PATCH", "/api/v1/review-config/areas/privacy", map[string]any{"unit_id": unit}, http.StatusForbidden)
	a.admin.do("PATCH", "/api/v1/review-config/areas/privacy", map[string]any{"unit_id": "00000000-0000-0000-0000-000000000001"}, http.StatusUnprocessableEntity)
	if got := a.admin.do("PATCH", "/api/v1/review-config/areas/privacy", map[string]any{"unit_id": unit}, 200); got["unit"] != "Ufficio legale" || got["waiting"].(float64) != 0 {
		t.Fatalf("competenza affidata: %v", got)
	}
	got := lead.do("GET", "/api/v1/reviews/"+rv["key"].(string), nil, 200)["review"].(map[string]any)
	if got["unassigned"] == true || got["team_id"] != unit || got["team"] != "Ufficio legale" {
		t.Fatalf("il parere già chiesto non è passato al reparto: %v", got)
	}

	a.admin.do("PATCH", "/api/v1/review-config/areas/architecture", map[string]any{"needed": false}, 200)
	if n := textRows(t, a.ten.TenantID, `select key from review_types where tenant_id=$1 and area_key='architecture' and not archived`); len(n) > 0 {
		t.Fatalf("valutazioni ancora accese per un parere che non serve: %v", n)
	}
}

// Un'approvazione affidata a un comitato ancora vuoto non resta muta: lo sa chi amministra.
func TestApprovalWithNobodyTellsAdministrators(t *testing.T) {
	c := newComitatiEnv(t, "nb")
	empty := c.admin.do("PATCH", "/api/v1/governance/bodies/"+c.bodyID, map[string]any{"name": "Comitato investimenti", "kind": "investment_committee",
		"chair_id": "", "quorum": 1, "members": []any{}}, http.StatusOK)
	if empty["chair_id"] != nil {
		t.Fatalf("il presidente si deve poter togliere: %v", empty)
	}
	c.admin.do("PATCH", "/api/v1/governance/bodies/"+c.bodyID, map[string]any{"name": "Comitato degli investimenti"}, http.StatusOK)
	_, key := c.toApproval("Archivio documentale", 300)
	nobody := `select m.display_name from notifications n join members m on m.tenant_id=n.tenant_id and m.id=n.member_id where n.tenant_id=$1 and n.kind='approval' and n.payload->>'event'='nobody'`
	if got := textRows(t, c.e.tenantID, nobody); len(got) != 0 {
		t.Fatalf("avviso prima del tempo: %v", got)
	}
	c.toCommittee(key)
	if got := textRows(t, c.e.tenantID, nobody); len(got) != 1 {
		t.Fatalf("chi amministra deve sapere che nessuno può decidere: %v", got)
	}
}

// «Inizia da qui» chiede di disegnare l'organigramma solo finché non c'è un reparto; poi chiede i team.
func TestTeamStepAsksForTeamsOnceDepartmentsExist(t *testing.T) {
	e := newBareEnv(t)
	e.admin.do("POST", startPath, map[string]any{"choice": "regulated", "finance": true}, http.StatusCreated)
	if s := setupStepOf(t, e.admin.do("GET", "/api/v1/setup", nil, http.StatusOK), "team"); s["reason"] != nil {
		t.Fatalf("senza reparti si disegna l'organigramma: %v", s)
	}
	e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Vendite", "kind": "department"}, http.StatusCreated)
	if s := setupStepOf(t, e.admin.do("GET", "/api/v1/setup", nil, http.StatusOK), "team"); s["reason"] != "no_teams" {
		t.Fatalf("con un reparto mancano i team: %v", s)
	}
}

// TestGroupThatSignsDocumentsIsInUse: un gruppo che firma i documenti del progetto lo dice nella sua scheda e non si
// cancella; ogni gruppo di partenza serve a qualcosa: lo cita un processo o un documento, o propone i ruoli alle sue
// persone.
func TestGroupThatSignsDocumentsIsInUse(t *testing.T) {
	e := newBareEnv(t)
	e.admin.do("POST", startPath, map[string]any{"choice": "regulated", "finance": true}, http.StatusCreated)
	for _, it := range e.admin.do("GET", "/api/v1/admin/groups", nil, http.StatusOK)["items"].([]any) {
		g := it.(map[string]any)
		usage := g["usage"].(map[string]any)
		documents := usage["documents"].([]any)
		if g["system"] != true && len(documents)+len(usage["processes"].([]any))+len(g["suggested_roles"].([]any)) == 0 {
			t.Errorf("il gruppo %v non serve a niente", g["name"])
		}
		if g["name"] == "Sicurezza" {
			if len(documents) == 0 {
				t.Errorf("Sicurezza firma dei documenti: %v", usage)
			}
			e.admin.do("DELETE", "/api/v1/admin/groups/"+g["id"].(string), nil, http.StatusConflict)
		}
	}
}
