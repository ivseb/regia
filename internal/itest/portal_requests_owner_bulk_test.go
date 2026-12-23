//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// Quasi vittorie dell'area lavoro: responsabile persona e comandi in blocco sulle richieste,
// portale con unità del profilo, più bozze dello stesso tipo e richieste simili.
func TestRequestsOwnerAndBlock(t *testing.T) {
	e := newSGEnv(t, "resp")
	dmU := e.member("demandmanager", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	viewer := e.member("viewer", tenant.MemberInput{Roles: []string{"viewer"}})

	mk := func(title string) (string, string) {
		r := dmU.do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)
		return r["id"].(string), r["key"].(string)
	}
	_, k1 := mk("Cassetto fiscale")
	_, k2 := mk("Archivio polizze")

	// «Prendi in carico»: la richiesta ha un responsabile persona.
	el := dmU.do("PUT", "/api/v1/work/elements/"+k1+"/assignee", map[string]any{"member_id": dmU.member}, http.StatusOK)
	if el["assignee_id"] != dmU.member {
		t.Fatalf("responsabile: %v", el["assignee_id"])
	}
	viewer.do("PUT", "/api/v1/work/elements/"+k1+"/assignee", map[string]any{"member_id": viewer.member}, http.StatusForbidden)
	el = dmU.do("PUT", "/api/v1/work/elements/"+k1+"/assignee", map[string]any{"member_id": ""}, http.StatusOK)
	if el["assignee_id"] != nil {
		t.Fatalf("responsabile tolto: %v", el["assignee_id"])
	}

	// Il contesto dei comandi in blocco delle richieste ha le loro fasi e nessuno sprint.
	ctx := dmU.do("GET", "/api/v1/work/bulk/context?type=business_request", nil, http.StatusOK)
	phases := map[string]bool{}
	for _, p := range ctx["phases"].([]any) {
		phases[p.(string)] = true
	}
	if !phases["Triage"] || phases["In sviluppo"] || len(ctx["sprints"].([]any)) != 0 {
		t.Fatalf("contesto delle richieste: %v", ctx)
	}

	// Comando in blocco: assegna due richieste; l'anteprima non cambia niente.
	in := map[string]any{"ids": []string{k1, k2}, "commands": []any{map[string]any{"kind": "assign", "value": dmU.member}}, "dry_run": true}
	if r := dmU.do("POST", "/api/v1/work/bulk", in, http.StatusOK); r["applied"].(float64) != 2 {
		t.Fatalf("anteprima: %v", r)
	}
	if d := dmU.do("GET", "/api/v1/elements/"+k2, nil, http.StatusOK); d["element"].(map[string]any)["assignee_id"] != nil {
		t.Fatal("l'anteprima ha cambiato il responsabile")
	}
	in["dry_run"] = false
	if r := dmU.do("POST", "/api/v1/work/bulk", in, http.StatusOK); r["applied"].(float64) != 2 || r["blocked"].(float64) != 0 {
		t.Fatalf("assegnazione in blocco: %v", r)
	}
	for _, k := range []string{k1, k2} {
		if d := dmU.do("GET", "/api/v1/elements/"+k, nil, http.StatusOK); d["element"].(map[string]any)["assignee_id"] != dmU.member {
			t.Fatalf("%s: responsabile %v", k, d["element"].(map[string]any)["assignee_id"])
		}
	}
	// Le richieste non si eliminano né si mettono in uno sprint.
	for _, cmd := range []map[string]any{{"kind": "delete"}, {"kind": "sprint", "value": "backlog"}} {
		r := dmU.do("POST", "/api/v1/work/bulk", map[string]any{"ids": []string{k1}, "commands": []any{cmd}}, http.StatusOK)
		if r["blocked"].(float64) != 1 {
			t.Fatalf("comando %v su una richiesta: %v", cmd["kind"], r)
		}
	}
	// L'ultimo comando si annulla anche sulle richieste.
	if r := dmU.do("POST", "/api/v1/work/bulk/undo", nil, http.StatusOK); r["restored"].(float64) != 2 {
		t.Fatalf("annulla: %v", r)
	}
	if d := dmU.do("GET", "/api/v1/elements/"+k1, nil, http.StatusOK); d["element"].(map[string]any)["assignee_id"] != nil {
		t.Fatal("l'annullamento non ha tolto il responsabile")
	}
}

func TestPortalUnitsDraftSimilar(t *testing.T) {
	e := newSGEnv(t, "portale")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	dmU := e.member("demandmanager", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	other := e.member("altra", tenant.MemberInput{Roles: []string{"editor"}})

	// Un albero con la radice e un'area; la persona è nell'area.
	root := admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Azienda", "kind": "company"}, http.StatusCreated)
	area := admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Area sinistri", "kind": "division", "parent_id": root["id"]}, http.StatusCreated)
	admin.do("PUT", "/api/v1/org/units/"+area["id"].(string)+"/members/"+dmU.member, map[string]any{"role": "member"}, http.StatusOK)

	p := dmU.do("GET", "/api/v1/portal", nil, http.StatusOK)
	if p["my_unit"] != area["id"] {
		t.Fatalf("unità della persona: %v", p["my_unit"])
	}
	for _, u := range p["units"].([]any) {
		if u.(map[string]any)["key"] == root["id"] {
			t.Fatalf("la radice è tra le unità richiedenti: %v", p["units"])
		}
	}
	if p := other.do("GET", "/api/v1/portal", nil, http.StatusOK); p["my_unit"] != "" {
		t.Fatalf("chi non è in un'unità non ne ha una precompilata: %v", p["my_unit"])
	}
	// Con una richiesta già fatta, l'unità è quella dell'ultima.
	other.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Prima richiesta", "description": "Serve.", "requesting_unit_id": area["id"]}, http.StatusCreated)
	if p := other.do("GET", "/api/v1/portal", nil, http.StatusOK); p["my_unit"] != area["id"] {
		t.Fatalf("l'unità dell'ultima richiesta: %v", p["my_unit"])
	}

	// Più bozze dello stesso tipo (migrazione 0200): la seconda non sovrascrive la prima.
	d1 := dmU.do("POST", "/api/v1/portal/drafts", map[string]any{"type": "business_request", "title": "Prima", "step": 0}, http.StatusCreated)
	d2 := dmU.do("POST", "/api/v1/portal/drafts", map[string]any{"type": "business_request", "title": "Seconda", "step": 2}, http.StatusCreated)
	if d1["id"] == d2["id"] || d2["title"] != "Seconda" {
		t.Fatalf("la seconda bozza ha sovrascritto la prima: %v %v", d1, d2)
	}
	if n := len(dmU.do("GET", "/api/v1/portal", nil, http.StatusOK)["drafts"].([]any)); n != 2 {
		t.Fatalf("bozze: %d", n)
	}
	if o := other.do("POST", "/api/v1/portal/drafts", map[string]any{"type": "business_request", "title": "Altra"}, http.StatusCreated); o["id"] == d1["id"] {
		t.Fatal("la bozza è di un'altra persona")
	}

	// Richieste simili: parole in comune col titolo, solo tra quelle leggibili.
	r := dmU.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Modulo reclami clienti online"}, http.StatusCreated)
	dmU.do("POST", "/api/v1/elements/"+r["id"].(string)+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	sim := dmU.do("GET", "/api/v1/portal/similar?q=Nuovo+modulo+per+i+reclami+dei+clienti", nil, http.StatusOK)["items"].([]any)
	if len(sim) != 1 || sim[0].(map[string]any)["key"] != r["key"] {
		t.Fatalf("richieste simili: %v", sim)
	}
	if sim := dmU.do("GET", "/api/v1/portal/similar?q=Qualcosa+di+completamente+diverso", nil, http.StatusOK)["items"].([]any); len(sim) != 0 {
		t.Fatalf("simili inattese: %v", sim)
	}
	if sim := dmU.do("GET", "/api/v1/portal/similar?q=ab", nil, http.StatusOK)["items"].([]any); len(sim) != 0 {
		t.Fatalf("un testo troppo corto non cerca: %v", sim)
	}
}

// Chi usa solo il portale sa che una richiesta simile di altri esiste, ma non quale; di quelle riservate o in uno spazio
// ad accesso ristretto non sa nemmeno questo.
func TestPortalSimilarUnreadable(t *testing.T) {
	e := newSGEnv(t, "simili")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	asker := e.member("elena", tenant.MemberInput{Roles: []string{"requester"}})
	r := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Portale sinistri per i clienti auto"}, http.StatusCreated)
	const near, far = "Un+portale+dove+i+clienti+seguono+il+loro+sinistro", "Nuove+sedie+per+la+sala+riunioni+clienti"
	look := func(c *user, q string) (int, bool) {
		t.Helper()
		found := c.do("GET", "/api/v1/portal/similar?q="+q, nil, http.StatusOK)
		if strings.Contains(fmtJSON(found), r["key"].(string)) != (c == admin) && q == near {
			t.Fatalf("codice della richiesta: %v", found)
		}
		return len(found["items"].([]any)), found["others"].(bool)
	}
	if n, others := look(asker, near); n != 0 || !others {
		t.Fatalf("esiste ma non si legge: %d %v", n, others)
	}
	for _, q := range []string{far, "sinistri", "ab"} {
		if _, others := look(asker, q); others {
			t.Fatalf("avviso inatteso per %q", q)
		}
	}
	if n, others := look(admin, near); n != 1 || others {
		t.Fatalf("chi legge vede la richiesta, non l'avviso: %d %v", n, others)
	}
	space := func(sql string) {
		t.Helper()
		if _, err := testDB.Owner.Exec(context.Background(), sql+` where tenant_id = $1 and id = (select space_id from elements where id = $2)`, e.tenantID, r["id"]); err != nil {
			t.Fatal(err)
		}
	}
	space(`update spaces set settings = settings || '{"access":"restricted"}'`)
	if _, others := look(asker, near); others {
		t.Fatal("una richiesta in uno spazio ad accesso ristretto si annuncia")
	}
	space(`update spaces set settings = settings - 'access'`)
	if _, others := look(asker, near); !others {
		t.Fatal("tolta la restrizione l'avviso torna")
	}
	admin.do("PUT", "/api/v1/elements/"+r["id"].(string)+"/confidential", map[string]any{"on": true}, http.StatusOK)
	if _, others := look(asker, near); others {
		t.Fatal("una richiesta riservata si annuncia")
	}
}
