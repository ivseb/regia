//go:build devtools

package itest

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"regia/internal/platform/tenant"
)

// extraProject crea un altro progetto dalla richiesta e ne restituisce chiave e identificativo.
func extraProject(t *testing.T, u *user, requestKey, creationKey, title string) (key, id string) {
	t.Helper()
	out := u.do("POST", "/api/v1/demand/requests/"+requestKey+"/project",
		map[string]any{"additional_project_key": creationKey, "title": title}, http.StatusOK)
	p := out["project"].(map[string]any)
	if out["created"] != true || p["title"] != title {
		t.Fatalf("progetto aggiuntivo: %v", out)
	}
	return p["key"].(string), p["id"].(string)
}

// projectBudget è il budget approvato che il progetto mostra; -1 se non ne ha.
func projectBudget(u *user, key string) int64 {
	n := u.do("GET", "/api/v1/projects/"+key+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)
	b, ok := n["budget"].(map[string]any)
	if !ok {
		return -1
	}
	return i64(b["approved_cents"])
}

// Più progetti dalla stessa richiesta: budget e interventi stanno su uno solo, chiudere un progetto non chiude la
// richiesta finché ce n'è un altro, e il perimetro passa a un altro progetto solo quando chi lo portava è annullato.
func TestSeveralProjectsFromOneRequest(t *testing.T) {
	e := newBudgetEnv(t, "piup")
	period, ids := e.baseTree()
	reqKey, reqID, prjKey, prjID, _ := e.returnPair("Portale agenti", period, ids["dev"])
	budgetApprovato(t, reqID)
	path := "/api/v1/demand/requests/" + reqKey + "/project"
	total := projectBudget(e.admin, prjKey)
	if total <= 0 {
		t.Fatalf("il primo progetto porta il budget della richiesta: %d", total)
	}

	// La creazione ordinaria ritrova il primo; una chiave che non è un UUID si rifiuta.
	if out := e.admin.do("POST", path, nil, http.StatusOK); out["created"] != false || out["project"].(map[string]any)["id"] != prjID {
		t.Fatalf("creazione ordinaria: %v", out)
	}
	if c := errorCode(e.admin.doRaw("POST", path, map[string]any{"additional_project_key": "due"})); c != "validation.projects.additional_project_key" {
		t.Fatalf("chiave non valida: %q", c)
	}

	// Due invii insieme con la stessa chiave: nasce un progetto solo.
	const key1 = "fe731f24-876a-486f-a2ec-b44c02eaaf3f"
	var wg sync.WaitGroup
	got := make([]map[string]any, 3)
	for i := range got {
		wg.Go(func() {
			got[i] = e.admin.do("POST", path, map[string]any{"additional_project_key": key1, "title": "App agenti"}, http.StatusOK)
		})
	}
	wg.Wait()
	created := 0
	extra := got[0]["project"].(map[string]any)
	for _, g := range got {
		if g["created"] == true {
			created++
		}
		if g["project"].(map[string]any)["id"] != extra["id"] {
			t.Fatalf("invii ripetuti: progetti diversi %v", got)
		}
	}
	if created != 1 || extra["id"] == prjID || extra["title"] != "App agenti" {
		t.Fatalf("invii ripetuti: %d creati, %v", created, extra)
	}
	extraKey := extra["key"].(string)

	// Il nuovo progetto non conta una seconda volta budget e interventi, e il primo non perde i suoi.
	if b := projectBudget(e.admin, extraKey); b != -1 {
		t.Fatalf("il progetto aggiuntivo mostra il budget della richiesta: %d", b)
	}
	if b := projectBudget(e.admin, prjKey); b != total {
		t.Fatalf("il budget del primo progetto è cambiato: %d invece di %d", b, total)
	}
	list := e.admin.do("GET", path, nil, http.StatusOK)
	if ps := list["projects"].([]any); len(ps) != 2 || list["project"].(map[string]any)["id"] != prjID || list["can_add"] != true || list["can_create"] != false {
		t.Fatalf("progetti della richiesta: %v", list)
	}

	// Chi non modifica la richiesta non crea progetti.
	if _, err := tenant.AddMember(context.Background(), e.d, tenant.MemberInput{TenantSlug: e.slug, Email: "legge@" + e.slug + ".test", Name: "Legge",
		Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	reader := login(t, e.url, "legge@"+e.slug+".test", testPassword)
	if out := reader.do("GET", path, nil, http.StatusOK); out["can_add"] != false || out["can_create"] != false {
		t.Fatalf("azioni offerte a chi non può: %v", out)
	}
	reader.do("POST", path, map[string]any{"additional_project_key": "7b0c6b2e-5b56-4a0c-9f0e-0d9f4d1f3a11"}, http.StatusForbidden)

	// Chiudere il progetto aggiuntivo non tocca né la richiesta né il suo budget.
	pv := e.admin.do("GET", "/api/v1/projects/"+extraKey+"/close-preview", nil, http.StatusOK)
	if r := pv["requests"].([]any)[0].(map[string]any); r["stays_open"] != true || i64(pv["budget"].(map[string]any)["total_cents"]) != 0 {
		t.Fatalf("anteprima della chiusura: %v", pv)
	}
	e.admin.do("POST", "/api/v1/projects/"+extraKey+"/close-return", map[string]any{"reason": "Non serve più"}, http.StatusOK)
	if s := e.statusOf(reqKey); s != "In esecuzione" {
		t.Fatalf("la richiesta va avanti con l'altro progetto: %q", s)
	}
	if n := e.tree(e.fin, period)["Progetto Portale agenti"]; i64(n["allocated_cents"]) != 3_000_000 {
		t.Fatalf("lo stanziamento del primo progetto non si tocca: %v", n)
	}
}

// Il business chiude un progetto tornato indietro: se la richiesta ne ha un altro, riprende da dov'era.
func TestReturnClosedKeepsRequestWithOtherProjects(t *testing.T) {
	e := newBudgetEnv(t, "piur")
	period, ids := e.baseTree()
	reqKey, reqID, prjKey, _, _ := e.returnPair("Portale clienti", period, ids["dev"])
	budgetApprovato(t, reqID)
	extraKey, extraID := extraProject(t, e.admin, reqKey, "0392f3be-93c0-4b9d-868e-c5c2f811b6c4", "App clienti")

	e.admin.do("POST", "/api/v1/projects/"+extraKey+"/return", map[string]any{"reason": "Così non si può"}, http.StatusCreated)
	if s := e.statusOf(reqKey); s != "Da ridecidere" {
		t.Fatalf("la richiesta torna al business: %q", s)
	}
	e.sponsor.do("POST", "/api/v1/portal/requests/"+reqKey+"/return/decide", map[string]any{"decision": "close", "note": "Basta il portale"}, http.StatusOK)
	if s := e.statusOf(extraKey); s != "Annullato" {
		t.Fatalf("il progetto tornato indietro si annulla: %q", s)
	}
	if s := e.statusOf(reqKey); s != "In esecuzione" {
		t.Fatalf("la richiesta riprende con l'altro progetto: %q", s)
	}

	// Annullato anche il primo, un altro progetto può prendersi budget e interventi.
	otherKey, otherID := extraProject(t, e.admin, reqKey, "3e0f7a52-3c4b-4f0e-8f27-5a5b0d2f9c10", "Sito clienti")
	candidates := func() bool {
		for _, it := range e.admin.do("GET", "/api/v1/projects/"+otherKey+"/request-candidates", nil, http.StatusOK)["items"].([]any) {
			if it.(map[string]any)["id"] == reqID {
				return true
			}
		}
		return false
	}
	if candidates() {
		t.Fatal("finché il primo progetto è vivo il perimetro della richiesta è suo")
	}
	total := projectBudget(e.admin, prjKey)
	if _, err := e.d.Owner.Exec(context.Background(), `update elements e set state_id = o.id, resolved_at = now() from element_types t, options o
		where e.ref = $1 and e.tenant_id = $2 and t.id = e.type_id and t.tenant_id = e.tenant_id and o.tenant_id = e.tenant_id
		  and o.option_set_id = t.state_set_id and o.category = 'cancelled'`, prjKey, e.tenantID); err != nil {
		t.Fatal(err)
	}
	if !candidates() {
		t.Fatal("annullato il primo progetto, la richiesta si può collegare")
	}
	e.admin.do("POST", "/api/v1/projects/"+otherKey+"/requests", map[string]any{"request": reqKey}, http.StatusOK)
	if b := projectBudget(e.admin, otherKey); b != total {
		t.Fatalf("il budget passa al progetto collegato: %d invece di %d", b, total)
	}
	var links int
	if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from project_requests where request_id::text = $1 and project_id::text in ($2, $3)`,
		reqID, otherID, extraID).Scan(&links); err != nil || links != 2 {
		t.Fatalf("legami della richiesta: %d %v", links, err)
	}
	if s := e.statusOf(reqKey); s != "In esecuzione" {
		t.Fatalf("collegare il progetto non muove la richiesta: %q", s)
	}
}

// Dove pianifica solo chi ha un incarico, chi può creare il progetto ne nomina comunque chi lo coordina: la prima nomina
// fa parte della creazione. Sostituirlo dopo resta riservato a chi pianifica.
func TestProjectFromRequestAppointsManagerWithMandates(t *testing.T) {
	e := newBudgetEnv(t, "pium")
	period, ids := e.baseTree()
	reqKey, reqID, _, _, _ := e.returnPair("Portale filiali", period, ids["dev"])
	budgetApprovato(t, reqID)
	e.admin.do("POST", "/api/v1/admin/responsibilities", map[string]any{"action": "rules", "note": "Incarichi espliciti", "rules": map[string]bool{"mandates": true, "coverage": true,
		"controlled_docs": true, "independent_reviews": true, "independent_bia": true, "benefits": true}}, http.StatusOK)

	path := "/api/v1/demand/requests/" + reqKey + "/project"
	if e.team.do("GET", path, nil, http.StatusOK)["can_add"] != true {
		t.Fatal("chi modifica la richiesta può creare un altro progetto")
	}
	out := e.team.do("POST", path, map[string]any{"additional_project_key": "c1f6e0c6-52a3-4f0e-9a57-0d1b2c3d4e5f", "title": "App filiali", "manager_id": e.pm.member}, http.StatusOK)
	key := out["project"].(map[string]any)["key"].(string)
	var managers int
	if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from role_assignments a join roles r on r.tenant_id = a.tenant_id and r.id = a.role_id
		where a.element_id::text = $1 and r.key = 'project_manager' and a.member_id::text = $2`, out["project"].(map[string]any)["id"], e.pm.member).Scan(&managers); err != nil || managers != 1 {
		t.Fatalf("chi coordina il nuovo progetto: %d %v", managers, err)
	}
	e.team.do("PUT", "/api/v1/elements/"+key+"/stakeholders/project_manager", map[string]any{"member_id": e.team.member, "reason": "prova"}, http.StatusForbidden)
}
