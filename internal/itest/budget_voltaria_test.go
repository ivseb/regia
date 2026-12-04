package itest

import (
	"net/http"
	"strings"
	"testing"
)

// Simulazione Voltaria, B1: un budget che supera il disponibile del nodo proposto dall'unità richiedente non parte.
// Prima l'invio scollegava il nodo e il budget veniva approvato fuori dai tetti.
func TestBudgetOltreIlNodoPropostoNonParte(t *testing.T) {
	e := newBudgetEnv(t, "bvb1")
	_, ids := e.baseTree() // Sviluppo: 150.000 €
	cat := e.categories()["CONS"]
	key, _ := e.richiestaConUnita("Data warehouse su cloud", e.dsv)

	b := e.nuovoBudget(key, cat, 20_000_000, nil) // 200.000 € su 150.000
	if b["allocation_id"] != ids["dev"] {
		t.Fatalf("il nodo dell'unità è proposto anche se non basta: %v", b)
	}
	id := b["id"].(string)
	r := e.fin.doRaw("POST", "/api/v1/finance/budgets/"+id+"/submit", nil)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "budget_exceeds_allocation") || !strings.Contains(r.body, "Sviluppo") {
		t.Fatalf("l'invio oltre il disponibile va rifiutato col nome dell'area: %d %s", r.status, r.body)
	}
	after := e.fin.do("GET", "/api/v1/finance/budgets/"+id, nil, http.StatusOK)
	if after["status"] != "draft" || after["allocation_id"] != ids["dev"] {
		t.Fatalf("resta in bozza e collegato al nodo: %v", after)
	}
	// Ridotto entro il disponibile, parte.
	e.fin.do("PUT", "/api/v1/finance/budgets/"+id+"/lines", map[string]any{"lines": []map[string]any{{"cost_category_id": cat, "amount_cents": 15_000_000}}}, http.StatusOK)
	e.fin.do("POST", "/api/v1/finance/budgets/"+id+"/submit", nil, http.StatusOK)
}

// Simulazione Voltaria, B2: speso e impegnato oltre il budget approvato si vedono subito (nella risposta e nei
// totali) e lo sponsor viene avvisato una volta sola.
func TestSforamentoDelBudgetSiSegnala(t *testing.T) {
	e := newBudgetEnv(t, "bvb2")
	e.baseTree()
	cat := e.categories()["CONS"]
	key, _ := e.richiestaConUnita("Rinnovo delle casse", e.dsv)
	b := e.nuovoBudget(key, cat, 1_000_000, nil) // 10.000 €
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")

	costo := func(kind string, cents int64, ref string) map[string]any {
		return e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": key, "cost_category_id": cat, "entry_date": "2026-05-10",
			"kind": kind, "amount_cents": cents, "source": "invoice", "source_ref": ref, "description": "Fornitura"}, http.StatusCreated)
	}
	if c := costo("actual", 700_000, "F-1"); c["budget_overrun"] != nil {
		t.Fatalf("sotto il budget non c'è sforamento: %v", c)
	}
	c := costo("committed", 500_000, "O-1") // 7.000 + 5.000 = 12.000 su 10.000
	ov, _ := c["budget_overrun"].(map[string]any)
	if ov == nil || ov["element_key"] != key || i64(ov["over_cents"]) != 200_000 || i64(ov["exposure_cents"]) != 1_200_000 {
		t.Fatalf("lo sforamento si dice a chi registra: %v", c)
	}
	costo("actual", 100_000, "F-2")

	tot := e.fin.do("GET", "/api/v1/demand/requests/"+key+"/finance", nil, http.StatusOK)
	if i64(tot["overrun_cents"]) != 300_000 {
		t.Fatalf("totali con lo sforamento: %v", tot)
	}
	n := 0
	for _, it := range e.sponsor.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		if p, _ := m["payload"].(map[string]any); m["kind"] == "budget" && p["event"] == "budget_overrun" {
			n++
			if p["key"] != key || i64(p["approved_cents"]) != 1_000_000 {
				t.Fatalf("avviso: %v", m)
			}
		}
	}
	if n != 1 {
		t.Fatalf("lo sponsor riceve un solo avviso di sforamento, ne ha %d", n)
	}
}
