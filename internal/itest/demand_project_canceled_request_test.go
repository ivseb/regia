//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Annullato il progetto, la richiesta non resta appesa: torna a chi governa la domanda nella fase «Progetto
// annullato», da cui si chiude oppure si rimette in portafoglio. Rientrando in portafoglio nasce un progetto nuovo;
// quello annullato resta tra i collegamenti della richiesta.
func TestCancelledProjectRequestReturnsToDemand(t *testing.T) {
	e := newDpEnv(t, "pan")
	admin, sponsor, estraneo := e.users["admin"], e.users["sponsor"], e.users["estraneo"]
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	move := func(u *user, ref, to, comment string, status int) map[string]any {
		t.Helper()
		return u.do("POST", "/api/v1/elements/"+ref+"/transitions", map[string]any{"to": to, "comment": comment}, status)
	}
	inPortfolio := func(title string) (id, key string) {
		t.Helper()
		unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Unità " + title, "kind": "division"}, http.StatusCreated)
		br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "description": "Un bisogno del business.",
			"sponsor_id": sponsor.member, "requesting_unit_id": unit["id"], "estimate_high_cents": 500_000,
			"fields": map[string]any{"obiettivi": "- Uno", "requisiti_business": "- Uno", "benefici_attesi": "Meno code", "perimetro_vincoli": "Nessuno"}}, http.StatusCreated)
		id, key = br["id"].(string), br["key"].(string)
		move(admin, id, "Candidata", "", http.StatusOK)
		move(admin, id, "In messa a punto", "", http.StatusOK)
		team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Canali", "lead_id": e.users["lead"].member}, http.StatusCreated)
		for _, code := range []string{"WEB", "APP", "CRM"} {
			app := admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": code, "code": code, "team_id": team["id"]}, http.StatusCreated)
			admin.do("POST", "/api/v1/demand/requests/"+key+"/impacts", map[string]any{"application_id": app["id"], "change_kind": "change", "estimate_effort_days": 5}, http.StatusCreated)
		}
		budgetApprovato(t, id)
		admin.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"period_from": "2027-Q1", "period_to": "2027-Q3"}, http.StatusNoContent)
		move(admin, id, "Verifica del budget", "", http.StatusOK)
		for _, it := range sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if obj(it)["element_key"] == key {
				sponsor.do("POST", "/api/v1/approvals/steps/"+obj(it)["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
			}
		}
		if s := state(t, admin, key); s != "In portafoglio" {
			t.Fatalf("%s dopo l'approvazione: %s", key, s)
		}
		return id, key
	}
	project := func(key string) map[string]any {
		t.Helper()
		return obj(admin.do("GET", "/api/v1/demand/requests/"+key+"/project", nil, http.StatusOK)["project"])
	}

	// --- Il progetto annullato riporta la richiesta a chi governa la domanda -------------------------------
	id, key := inPortfolio("Apertura conto online")
	p1 := project(key)
	parts := func(p map[string]any) map[string]map[string]any {
		t.Helper()
		plan := admin.do("GET", "/api/v1/projects/"+p["key"].(string)+"/plan", nil, http.StatusOK)
		byImpact := map[string]map[string]any{}
		for _, item := range plan["items"].([]any) {
			wp := obj(item)
			if wp["kind"] != "work_package" {
				continue
			}
			im, _ := obj(wp["impact"])["key"].(string)
			if im == "" || byImpact[im] != nil || wp["estimate_effort_days"] != float64(5) {
				t.Fatalf("origine, unicità e stima della parte: %v", wp)
			}
			byImpact[im] = wp
		}
		if len(byImpact) != 3 {
			t.Fatalf("%v: attese tre parti dai tre impatti, trovate %d", p["key"], len(byImpact))
		}
		return byImpact
	}
	before := parts(p1)
	var accepted string
	for im, wp := range before {
		accepted = im
		move(admin, wp["id"].(string), "Proposto", "", http.StatusOK)
		move(e.users["lead"], wp["id"].(string), "Accettato", "", http.StatusOK)
		break
	}
	if p1["key"] == nil {
		t.Fatalf("dall'ingresso in portafoglio nasce il progetto: %v", p1)
	}
	// Finché il progetto è aperto il passaggio a mano non esiste.
	move(admin, id, "Progetto annullato", "ci provo", http.StatusUnprocessableEntity)
	// In questo processo una regola sposta la richiesta: la conferma non dice che resta dov'è.
	if steps := jsonString(admin.do("GET", "/api/v1/elements/"+p1["id"].(string), nil, http.StatusOK)["transitions"]); strings.Contains(steps, "linked_stay") || !strings.Contains(steps, "open_packages") {
		t.Fatalf("avvisi dell'annullamento: %s", steps)
	}
	move(admin, p1["id"].(string), "Annullato", "Il fornitore si è ritirato", http.StatusOK)
	if s := state(t, admin, key); s != "Progetto annullato" {
		t.Fatalf("annullato il progetto la richiesta torna a chi governa la domanda: %s", s)
	}
	// Non è più ferma: chi la governa la può rimettere a posto.
	if det := admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK); det["frozen"] == true {
		t.Fatal("la richiesta col progetto annullato non è ferma")
	}
	inProject := func() bool {
		plan := admin.do("GET", "/api/v1/demand/requests/"+key+"/plan", nil, http.StatusOK)
		return obj(plan["request"])["in_project"] == true
	}
	if inProject() {
		t.Fatal("la roadmap non deve più demandare la pianificazione al progetto annullato")
	}
	for _, v := range sponsor.do("GET", "/api/v1/portal", nil, http.StatusOK)["requests"].([]any) {
		if obj(v)["key"] == key && obj(v)["returned"] == true {
			t.Fatal("il rientro interno non è una bozza da completare per lo sponsor")
		}
	}
	// Chi governa la domanda la trova in «Da fare», con il progetto annullato; chi non c'entra no.
	todo := func(u *user) string {
		t.Helper()
		return jsonString(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["requests"])
	}
	if got := todo(admin); !strings.Contains(got, `"project_cancelled"`) || !strings.Contains(got, key) || !strings.Contains(got, p1["key"].(string)) {
		t.Fatalf("la richiesta col progetto annullato è tra le cose da fare di chi governa la domanda: %s", got)
	}
	if got := todo(estraneo); strings.Contains(got, `"project_cancelled"`) {
		t.Fatalf("chi non ha un ruolo sulla richiesta non la trova tra le sue cose da fare: %s", got)
	}
	// Se nessuno governa la domanda la richiesta non resta ferma di nascosto: la trova chi amministra.
	d := needDB(t)
	demandGroup := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Owner.Exec(context.Background(), sql, append([]any{e.tenID}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	demandGroup(`delete from group_members gm using groups g where g.tenant_id = gm.tenant_id and g.id = gm.group_id
		and g.name = 'Demand management' and g.tenant_id = $1`)
	if got := todo(admin); !strings.Contains(got, `"project_cancelled"`) {
		t.Fatalf("gruppo vuoto: la richiesta tornata indietro arriva a chi amministra: %s", got)
	}
	if got := todo(estraneo); strings.Contains(got, `"project_cancelled"`) {
		t.Fatalf("gruppo vuoto: chi non amministra non la trova: %s", got)
	}
	demandGroup(`insert into group_members (tenant_id, group_id, member_id)
		select g.tenant_id, g.id, $2 from groups g where g.tenant_id = $1 and g.name = 'Demand management'`, admin.member)
	// I due passaggi sono di chi governa la domanda, con la motivazione.
	// La pagina della richiesta dice la stessa cosa: tocca a chi può decidere, e il progetto si presenta come annullato.
	if got := jsonString(admin.do("GET", "/api/v1/elements/"+key+"/path", nil, http.StatusOK)["todo"]); !strings.Contains(got, `"project_cancelled"`) {
		t.Fatalf("«Cosa faccio adesso» deve dire a chi governa la domanda di decidere: %s", got)
	}
	if rp := admin.do("GET", "/api/v1/demand/requests/"+key+"/project", nil, http.StatusOK); rp["cancelled"] != true {
		t.Fatalf("il progetto della richiesta deve risultare annullato: %v", rp)
	}
	move(estraneo, id, "Chiusa", "non mi serve", http.StatusForbidden)
	move(admin, id, "In portafoglio", "", http.StatusUnprocessableEntity)

	// --- Rimessa in portafoglio: nasce un progetto nuovo, quello annullato resta collegato -----------------
	move(admin, id, "In portafoglio", "Si riparte con un altro fornitore", http.StatusOK)
	p2 := project(key)
	if !inProject() {
		t.Fatal("il nuovo progetto deve guidare la pianificazione")
	}
	again, history := parts(p2), parts(p1)
	for im, old := range before {
		wp := again[im]
		if history[im]["id"] != old["id"] || wp["id"] == old["id"] || wp["state"] != "Da pianificare" || len(wp["epics"].([]any)) != 0 {
			t.Fatalf("%s: il rientro deve preservare lo storico e chiedere una nuova accettazione: %v", im, wp)
		}
	}
	if len(history[accepted]["epics"].([]any)) != 1 {
		t.Fatal("l'epic del tentativo precedente deve restare nel primo piano")
	}
	move(admin, again[accepted]["id"].(string), "Proposto", "", http.StatusOK)
	move(e.users["lead"], again[accepted]["id"].(string), "Accettato", "", http.StatusOK)
	fresh := parts(p2)[accepted]["epics"].([]any)
	if len(fresh) != 1 || obj(fresh[0])["id"] == obj(history[accepted]["epics"].([]any)[0])["id"] {
		t.Fatal("ogni tentativo deve avere la propria epic")
	}
	if p2["key"] == nil || p2["key"] == p1["key"] {
		t.Fatalf("rientrando in portafoglio nasce un progetto nuovo: prima %v, ora %v", p1["key"], p2["key"])
	}
	if s := state(t, admin, p2["key"].(string)); s == "Annullato" {
		t.Fatalf("il progetto nuovo è aperto: %s", s)
	}
	linked := false
	links := admin.do("GET", "/api/v1/elements/"+key+"/links", nil, http.StatusOK)
	for _, it := range links["relations"].([]any) {
		linked = linked || obj(it)["key"] == p1["key"]
	}
	if !linked {
		t.Fatalf("il progetto annullato resta tra i collegamenti della richiesta: %s", jsonString(links))
	}
	// Annullato anche il secondo, la richiesta si chiude.
	move(admin, p2["id"].(string), "Annullato", "Non si fa più", http.StatusOK)
	if s := state(t, admin, key); s != "Progetto annullato" {
		t.Fatalf("anche il secondo annullamento riporta la richiesta: %s", s)
	}
	move(admin, id, "Chiusa", "Il bisogno non c'è più", http.StatusOK)
	if got := todo(admin); strings.Contains(got, `"project_cancelled"`) {
		t.Fatalf("chiusa la richiesta la voce esce da «Da fare»: %s", got)
	}
	if s := state(t, admin, key); s != "Chiusa" {
		t.Fatalf("la richiesta chiusa da chi governa la domanda: %s", s)
	}
}
