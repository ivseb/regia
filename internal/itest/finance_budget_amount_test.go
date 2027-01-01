//go:build devtools

package itest

import (
	"net/http"
	"sort"
	"strings"
	"testing"

	"regia/internal/modules/finance"
	"regia/internal/platform/tenant"
)

// Chi chiude la catena può approvare un importo più basso di quello presentato.
func TestBudgetApprovesLowerAmount(t *testing.T) {
	e := newBudgetEnv(t, "bimp")
	period, ids := e.baseTree() // Sviluppo: 150.000 €
	var codes []string
	for c := range e.categories() {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	if len(codes) < 3 {
		t.Fatalf("categorie: %v", codes)
	}
	cats := e.categories()
	key, id := e.requestWithUnit("Piattaforma casse", e.dsv)
	if r := e.admin.doRaw("PUT", "/api/v1/elements/"+id+"/stakeholders/project_manager", map[string]any{"member_id": e.pm.member}); r.status/100 != 2 {
		t.Fatalf("project manager: %d %s", r.status, r.body)
	}
	// 40.000,01 € (un solo passo, lo sponsor): tre righe che, ridotte a 30.000 €, non si dividono al centesimo.
	amounts := []int64{2_000_001, 1_500_000, 500_000}
	var lines []map[string]any
	for i, a := range amounts {
		lines = append(lines, map[string]any{"cost_category_id": cats[codes[i]], "amount_cents": a})
	}
	b := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": e.fy, "lines": lines}, http.StatusCreated)
	bid := b["id"].(string)
	e.fin.do("POST", "/api/v1/finance/budgets/"+bid+"/submit", nil, http.StatusOK)

	step := func(u *user) string {
		t.Helper()
		for _, it := range u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if m := it.(map[string]any); m["stage"] == "Budget 2026 · v1" {
				return m["step_id"].(string)
			}
		}
		t.Fatal("nessun passo del budget nella posta")
		return ""
	}
	sid := step(e.sponsor)
	path := "/api/v1/approvals/steps/" + sid + "/approved-amount"

	// Chi non decide il passo non indica l'importo; chi decide vede che può.
	e.fin.do("PUT", path, map[string]any{"approved_cents": 3_000_000}, http.StatusForbidden)
	rev := e.sponsor.do("GET", "/api/v1/approvals/steps/"+sid+"/budget", nil, http.StatusOK)
	if rev["can_set_amount"] != true {
		t.Fatalf("lo sponsor decide l'ultimo passo: %v", rev["can_set_amount"])
	}
	// Più alto del presentato: rifiutato con un errore chiaro. Zero: va respinto, non approvato a zero.
	r := e.sponsor.doRaw("PUT", path, map[string]any{"approved_cents": 4_500_000})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "approved_amount_over") {
		t.Fatalf("importo oltre il presentato: %d %s", r.status, r.body)
	}
	e.sponsor.do("PUT", path, map[string]any{"approved_cents": 0}, http.StatusUnprocessableEntity)
	// Uguale al presentato: nessuna riduzione.
	got := e.sponsor.do("PUT", path, map[string]any{"approved_cents": 4_000_001}, http.StatusOK)
	if got["approved_cents"] != nil {
		t.Fatalf("uguale al presentato non riduce: %v", got)
	}
	// Per approvare meno serve il perché.
	r = e.sponsor.doRaw("PUT", path, map[string]any{"approved_cents": 3_000_000, "reason": "  "})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, `"reason"`) {
		t.Fatalf("riduzione senza motivo: %d %s", r.status, r.body)
	}
	got = e.sponsor.do("PUT", path, map[string]any{"approved_cents": 3_000_000, "reason": "Le casse del magazzino si fanno l'anno prossimo"}, http.StatusOK)
	if i64(got["approved_cents"]) != 3_000_000 || i64(got["presented_cents"]) != 4_000_001 {
		t.Fatalf("importo indicato: %v", got)
	}
	if pend := e.fin.do("GET", "/api/v1/finance/budgets/"+bid, nil, http.StatusOK); i64(pend["total_cents"]) != 4_000_001 || i64(pend["approved_target_cents"]) != 3_000_000 {
		t.Fatalf("finché non decide, il budget è quello presentato: %v", pend)
	}

	e.sponsor.do("POST", "/api/v1/approvals/steps/"+sid+"/decision", map[string]any{"decision": "approved_with_conditions", "comment": "ridurre a 30 mila",
		"conditions": "Ridurre a 30.000 €"}, http.StatusNoContent)
	ap := e.fin.do("GET", "/api/v1/finance/budgets/"+bid, nil, http.StatusOK)
	if ap["reduction_reason"] != "Le casse del magazzino si fanno l'anno prossimo" {
		t.Fatalf("il motivo resta scritto sul budget: %v", ap["reduction_reason"])
	}
	if ap["status"] != "approved" || i64(ap["total_cents"]) != 3_000_000 || i64(ap["presented_cents"]) != 4_000_001 || ap["approved_target_cents"] != nil {
		t.Fatalf("approvato ridotto: %v", ap)
	}
	// Le righe ridotte in proporzione (arrotondate per difetto) e il resto sull'ultima: la somma torna al centesimo.
	var sum int64
	ls := ap["lines"].([]any)
	for _, l := range ls {
		a := i64(l.(map[string]any)["amount_cents"])
		if a < 0 {
			t.Fatalf("riga negativa: %v", ls)
		}
		sum += a
	}
	if sum != 3_000_000 {
		t.Fatalf("la somma delle righe ridotte è il totale approvato: %d (%v)", sum, ls)
	}
	// L'albero impegna l'importo approvato, non quello presentato.
	if n := e.tree(e.fin, period)["Sviluppo"]; i64(n["committed_cents"]) != 3_000_000 {
		t.Fatalf("impegnato di Sviluppo: %v (id %s)", n, ids["dev"])
	}
	// Chi ha preparato il budget lo viene a sapere, con il perché; chi ha deciso no.
	ev := e.eventi(e.fin, "budget_reduced")
	if len(ev) != 1 || i64(ev[0]["presented_cents"]) != 4_000_001 || i64(ev[0]["approved_cents"]) != 3_000_000 || ev[0]["note"] != "Le casse del magazzino si fanno l'anno prossimo" {
		t.Fatalf("avviso a chi ha preparato: %v", ev)
	}
	if ev := e.eventi(e.pm, "budget_reduced"); len(ev) != 1 {
		t.Fatalf("avviso a chi guida il lavoro: %v", ev)
	}
	if ev := e.eventi(e.sponsor, "budget_reduced"); len(ev) != 0 {
		t.Fatalf("chi ha ridotto lo sa già: %v", ev)
	}
	// Nell'audit resta l'importo presentato.
	var n int
	if err := e.d.Owner.QueryRow(t.Context(), `select count(*) from audit_log where tenant_id = $1 and action = 'budget.reduce' and entity_id = $2
		and (payload->>'presented_cents')::bigint = 4000001 and (payload->>'approved_cents')::bigint = 3000000`, e.tenantID, bid).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit della riduzione: %d %v", n, err)
	}

	// Una richiesta respinta scarta l'indicazione e il budget resta quello presentato.
	key2, _ := e.requestWithUnit("Altro progetto", e.dsv)
	b2 := e.newBudget(key2, cats["CONS"], 4_000_000, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b2["id"].(string)+"/submit", nil, http.StatusOK)
	s2 := step(e.sponsor)
	e.sponsor.do("PUT", "/api/v1/approvals/steps/"+s2+"/approved-amount", map[string]any{"approved_cents": 1_000_000, "reason": "Solo la prima parte"}, http.StatusOK)
	e.sponsor.do("POST", "/api/v1/approvals/steps/"+s2+"/decision", map[string]any{"decision": "rejected", "comment": "no"}, http.StatusNoContent)
	back := e.fin.do("GET", "/api/v1/finance/budgets/"+b2["id"].(string), nil, http.StatusOK)
	if back["status"] != "draft" || i64(back["total_cents"]) != 4_000_000 || back["approved_target_cents"] != nil || back["presented_cents"] != nil {
		t.Fatalf("respinto: %v", back)
	}
	// Con la richiesta già decisa non si indica più nulla.
	e.sponsor.do("PUT", "/api/v1/approvals/steps/"+s2+"/approved-amount", map[string]any{"approved_cents": 1_000_000, "reason": "Tardi"}, http.StatusConflict)
}

// Il messaggio di un budget che non sta nello stanziamento ha sempre il nome dell'area, anche per un nodo di progetto
// (prima poteva restare vuoto: «supera lo stanziamento di «»»).
func TestBudgetOverAllocationAlwaysHasAreaName(t *testing.T) {
	e := newBudgetEnv(t, "bimn")
	period, ids := e.baseTree()
	cat := e.categories()["CONS"]
	key, elID := e.request("Nuovo CRM")
	proj := e.alloc(e.dev, period, ids["dev"], map[string]any{"element_id": elID, "amount_cents": 1_000_000, "nature": "opex"}, http.StatusCreated)["id"].(string)
	b := e.newBudget(key, cat, 5_000_000, map[string]any{"allocation_id": proj})
	r := e.fin.doRaw("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "budget_exceeds_allocation") {
		t.Fatalf("invio oltre il nodo di progetto: %d %s", r.status, r.body)
	}
	if strings.Contains(r.body, "«»") || strings.Contains(r.body, `"label":""`) || !strings.Contains(r.body, key) {
		t.Fatalf("il nome dell'area non può mancare: %s", r.body)
	}
	// Anche nel nodo di un'unità.
	k2, _ := e.requestWithUnit("Altro", e.dsv)
	b2 := e.newBudget(k2, cat, 20_000_000, nil)
	r = e.fin.doRaw("POST", "/api/v1/finance/budgets/"+b2["id"].(string)+"/submit", nil)
	if r.status != http.StatusUnprocessableEntity || strings.Contains(r.body, "«»") || !strings.Contains(r.body, "Sviluppo") {
		t.Fatalf("nome dell'unità: %d %s", r.status, r.body)
	}
}

// Chi decide in seduta vede i numeri dello stanziamento dell'area senza avere finance.read;
// non per questo legge l'albero.
func TestSessionShowsAllocationToDecider(t *testing.T) {
	c := newComitatiEnv(t, "sedall")
	if err := tenant.Provision(t.Context(), testDB, c.e.slug, []tenant.Provisioner{finance.Provision}); err != nil {
		t.Fatal(err)
	}
	fin := c.e.member("finanza", tenant.MemberInput{Roles: []string{"editor", "finance"}})
	// Un'area con 600.000 € di stanziamento.
	unit := c.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Sviluppo", "code": "DEV", "kind": "department"}, http.StatusCreated)["id"].(string)
	fy := fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31", "envelope_cents": 100_000_000}, http.StatusCreated)["id"].(string)
	ps := fin.do("GET", "/api/v1/budget/periods?fiscal_year_id="+fy, nil, http.StatusOK)["items"].([]any)
	period, root := c.obj(ps[0])["id"].(string), c.obj(ps[0])["root_id"].(string)
	node := fin.do("POST", "/api/v1/budget/allocations", map[string]any{"period_id": period, "parent_id": root, "org_unit_id": unit, "amount_cents": 60_000_000}, http.StatusCreated)["id"].(string)

	r := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Piattaforma casse", "sponsor_id": c.spo.member,
		"estimate_low_cents": 10_000_000, "estimate_high_cents": 20_000_000}, http.StatusCreated)
	id, key := r["id"].(string), r["key"].(string)
	c.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	cats := map[string]string{}
	for _, cat := range fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		m := cat.(map[string]any)
		cats[m["code"].(string)] = m["id"].(string)
	}
	b := fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy, "allocation_id": node,
		"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 30_000_000}}}, http.StatusCreated)
	fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	steps := c.steps(key)
	c.spo.do("POST", "/api/v1/approvals/steps/"+c.obj(steps[0])["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	c.pmo.do("POST", "/api/v1/approvals/steps/"+c.obj(steps[1])["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)

	mid := c.heldMeeting(t, "2027-03-02T15:00:00+01:00")
	view := func(u *user) map[string]any {
		t.Helper()
		for _, it := range c.list(u.do("GET", "/api/v1/governance/meetings/"+mid, nil, http.StatusOK)["items"]) {
			if c.obj(it)["key"] == key {
				return c.obj(c.obj(it)["budget"])
			}
		}
		t.Fatal("il budget non è all'ordine del giorno")
		return nil
	}
	// Il consigliere del comitato non ha finance.read: vede comunque i numeri dell'area.
	bud := view(c.mem)
	if bud["numbers_known"] != true || bud["area"] != "Sviluppo" || i64(bud["allocated_cents"]) != 60_000_000 || i64(bud["available_cents"]) != 60_000_000 {
		t.Fatalf("numeri dell'area per chi decide: %v", bud)
	}
	// Ma non legge l'albero.
	if r := c.mem.doRaw("GET", "/api/v1/budget/tree?period_id="+period, nil); r.status == http.StatusOK && strings.Contains(r.body, "Sviluppo") {
		t.Fatalf("chi decide non legge l'albero: %s", r.body)
	}
	if r := c.mem.doRaw("GET", "/api/v1/finance/budgets/"+b["id"].(string), nil); r.status == http.StatusOK {
		t.Fatalf("chi decide non legge la finanza: %d", r.status)
	}
	// L'importo approvato si indica solo nell'ultimo passo: lo sponsor e il PMO non sono l'ultimo, il segretario del comitato sì.
	sid := func(i int) string { return c.obj(c.steps(key)[i])["id"].(string) }
	if r := c.spo.doRaw("PUT", "/api/v1/approvals/steps/"+sid(2)+"/approved-amount", map[string]any{"approved_cents": 20_000_000}); r.status == http.StatusOK {
		t.Fatalf("lo sponsor non decide il passo del comitato: %d %s", r.status, r.body)
	}
	c.seg.do("PUT", "/api/v1/approvals/steps/"+sid(2)+"/approved-amount", map[string]any{"approved_cents": 20_000_000, "reason": "Solo la prima parte"}, http.StatusOK)
	c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/items/"+key+"/decision", map[string]any{"decision": "approved", "note": "ok, a 200 mila"}, http.StatusOK)
	done := fin.do("GET", "/api/v1/finance/budgets/"+b["id"].(string), nil, http.StatusOK)
	if done["status"] != "approved" || i64(done["total_cents"]) != 20_000_000 || i64(done["presented_cents"]) != 30_000_000 {
		t.Fatalf("approvato in seduta per un importo più basso: %v", done)
	}
	// Chi non attende questa decisione non li vede: lo sponsor ha già deciso e non è dell'organo.
	if r := c.spo.doRaw("GET", "/api/v1/governance/meetings/"+mid, nil); r.status == http.StatusOK && strings.Contains(r.body, `"numbers_known":true`) {
		t.Fatalf("chi non decide non vede i numeri: %s", r.body)
	}
}
