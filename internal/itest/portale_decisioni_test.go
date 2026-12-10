package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// aggiungi crea un membro con i ruoli dati nell'organizzazione dell'ambiente e lo fa entrare.
func (e *ondataEnv) aggiungi(name string, roles ...string) *user {
	e.t.Helper()
	var slug string
	if err := e.d.Owner.QueryRow(context.Background(), `select slug from tenants where id = $1`, e.tenantID).Scan(&slug); err != nil {
		e.t.Fatal(err)
	}
	if _, err := tenant.AddMember(context.Background(), e.d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
		e.t.Fatal(err)
	}
	return login(e.t, e.dm.base, name+"@"+slug+".test", testPassword)
}

// G8 (verifica Voltaria): chi ha solo il ruolo «Richiedente» ed è sponsor di una richiesta vede nella sua
// posta il passo di approvazione del budget, ne legge le righe e decide, senza il permesso della finanza.
// Il portale si appoggia a queste tre chiamate (pages/Portal.tsx, «Tocca a te decidere»).
func TestPortaleSponsorRichiedenteDecide(t *testing.T) {
	e := newOndataEnv(t, "portaledec")
	rich := e.aggiungi("rich", "requester")

	r := e.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Budget 2026", "sponsor_id": rich.member}, http.StatusCreated)
	key, id := r["key"].(string), r["id"].(string)
	for _, to := range []string{"Inviata", "Triage", "Valutazione"} {
		e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_low_cents": 2_000_000, "estimate_high_cents": 4_000_000}, http.StatusNoContent)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Prioritizzazione"}, http.StatusOK)

	fy := e.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31"}, http.StatusCreated)["id"].(string)
	cats := map[string]string{}
	for _, c := range e.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		m := c.(map[string]any)
		cats[m["code"].(string)] = m["id"].(string)
	}
	b := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy,
		"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 3_000_000}}}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)

	// Il solo ruolo Richiedente non dà la finanza né la scrittura.
	rich.do("GET", "/api/v1/finance/overview", nil, http.StatusForbidden)

	// La posta: il passo del budget, con l'etichetta e l'importo da mostrare nel riquadro.
	var step map[string]any
	for _, it := range rich.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["approval_subject"] == "budget" && m["element_key"] == key {
			step = m
		}
	}
	if step == nil {
		t.Fatal("lo sponsor con il solo ruolo Richiedente non ha il passo nella posta")
	}
	if s, _ := step["stage"].(string); !strings.Contains(s, "2026") {
		t.Fatalf("etichetta del passo: %v", step["stage"])
	}
	if i64(step["amount_cents"]) != 3_000_000 {
		t.Fatalf("importo del passo: %v", step["amount_cents"])
	}
	// La pagina della richiesta nel portale si apre anche a chi deve decidere e non l'ha aperta, ma senza
	// passaggi di fase; a un estraneo no.
	pr := rich.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
	if acts, _ := pr["actions"].([]any); len(acts) != 0 || pr["edit"] != nil {
		t.Fatalf("lo sponsor che decide non deve poter far avanzare né modificare la richiesta: %v", pr)
	}
	e.cur.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusNotFound)
	// Le righe del budget in decisione e la decisione stessa.
	rv := rich.do("GET", "/api/v1/approvals/steps/"+step["step_id"].(string)+"/budget", nil, http.StatusOK)
	if bud := rv["budget"].(map[string]any); len(bud["lines"].([]any)) != 1 || i64(bud["total_cents"]) != 3_000_000 {
		t.Fatalf("budget in decisione: %v", rv)
	}
	// Respingere o rinviare senza nota non si può; con la nota sì.
	rich.do("POST", "/api/v1/approvals/steps/"+step["step_id"].(string)+"/decision", map[string]any{"decision": "rejected"}, http.StatusUnprocessableEntity)
	// L'avviso di firma resta «da leggere» finché non si decide…
	unreadSign := func() int {
		n := 0
		for _, it := range rich.notes() {
			if it["kind"] == "approval" && it["read_at"] == nil {
				n++
			}
		}
		return n
	}
	if unreadSign() == 0 {
		t.Fatal("lo sponsor non ha l'avviso di firma da leggere prima di decidere")
	}
	rich.do("POST", "/api/v1/approvals/steps/"+step["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	// …e si chiude da solo dopo la decisione.
	if n := unreadSign(); n != 0 {
		t.Fatalf("dopo la decisione l'avviso di firma è ancora da leggere (%d)", n)
	}
	for _, it := range rich.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if it.(map[string]any)["step_id"] == step["step_id"] {
			t.Fatal("il passo deciso è ancora nella posta")
		}
	}
	// Deciso il passo, la pagina della richiesta resta aperta allo sponsor (la conferma si legge lì).
	rich.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
}

// G17 (verifica Voltaria): il revisore legge la finanza, ma non scrive.
func TestRevisoreLeggeLaFinanza(t *testing.T) {
	e := newOndataEnv(t, "revfin")
	rev := e.aggiungi("revisore", "auditor")
	me := rev.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"].(map[string]any)
	perms := map[string]bool{}
	for _, p := range me["permissions"].([]any) {
		perms[p.(string)] = true
	}
	if !perms["finance.read"] || perms["finance.write"] || perms["element.write"] {
		t.Fatalf("permessi del revisore: %v", perms)
	}
	if me["menu_profile"] != "auditor" {
		t.Fatalf("profilo di menu: %v", me["menu_profile"])
	}
	rev.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)
	rev.do("POST", "/api/v1/finance/costs", map[string]any{"amount_cents": 1000, "description": "prova"}, http.StatusForbidden)
}
