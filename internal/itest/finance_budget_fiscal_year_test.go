//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Il plafond dell'esercizio vale anche per i budget senza area: non si inviano né si approvano oltre il plafond, e
// l'albero mostra i budget approvati senza area con i totali dell'esercizio.
func TestBudgetCeilingFiscalYear(t *testing.T) {
	e := newBudgetEnv(t, "bpla")
	period := e.smallExercise() // plafond 10.000 €
	cat := e.categories()["CONS"]
	e.approvaBudget("Primo senza area", cat, 600_000) // 6.000 €

	// Totali dell'albero: approvato di tutti i budget, residuo come in Finanza, elenco dei budget senza area.
	tr := e.fin.do("GET", "/api/v1/budget/tree?period_id="+period, nil, http.StatusOK)
	y, _ := tr["year"].(map[string]any)
	if y == nil || i64(y["envelope_cents"]) != 1_000_000 || i64(y["approved_cents"]) != 600_000 || i64(y["residual_cents"]) != 400_000 ||
		i64(y["unassigned_cents"]) != 600_000 || len(y["unassigned"].([]any)) != 1 {
		t.Fatalf("totali dell'esercizio: %v", y)
	}
	var root map[string]any
	for _, n := range e.tree(e.fin, period) {
		if n["kind"] == "root" {
			root = n
		}
	}
	if root == nil || i64(root["residual_cents"]) != 400_000 || i64(root["committed_cents"]) != 600_000 {
		t.Fatalf("la radice conta anche i budget senza area: %v", root)
	}
	if tr3 := e.dev.do("GET", "/api/v1/budget/tree?period_id="+period, nil, http.StatusOK); tr3["year"] != nil {
		t.Fatalf("i totali dell'esercizio sono della finanza: %v", tr3["year"])
	}

	// Invio oltre il plafond: rifiutato con plafond, approvato e disponibile, senza decimali inutili.
	key, _ := e.request("Oltre il plafond")
	b := e.newBudget(key, cat, 500_000, nil) // 5.000 € su 4.000 disponibili
	id := b["id"].(string)
	r := e.fin.doRaw("POST", "/api/v1/finance/budgets/"+id+"/submit", nil)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "budget_over_ceiling") || !strings.Contains(r.body, "4.000") ||
		!strings.Contains(r.body, "6.000") || strings.Contains(r.body, ",00") {
		t.Fatalf("invio oltre il plafond: %d %s", r.status, r.body)
	}
	e.fin.do("PUT", "/api/v1/finance/budgets/"+id+"/lines", map[string]any{"lines": []map[string]any{{"cost_category_id": cat, "amount_cents": 400_000}}}, http.StatusOK)
	e.fin.do("POST", "/api/v1/finance/budgets/"+id+"/submit", nil, http.StatusOK) // 4.000 su 4.000: entra
}

// Alla chiusura della catena il controllo si ripete: due budget inviati insieme non superano il plafond approvandoli.
func TestBudgetCeilingAtApproval(t *testing.T) {
	e := newBudgetEnv(t, "bpl2")
	e.smallExercise()
	cat := e.categories()["CONS"]
	for _, title := range []string{"Uno", "Due"} {
		key, _ := e.request(title)
		b := e.newBudget(key, cat, 600_000, nil) // 6.000 € ciascuno: da soli entrano, insieme no
		e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	}
	var steps []string
	for _, it := range e.sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["stage"] == "Budget 2026 · v1" {
			steps = append(steps, m["step_id"].(string))
		}
	}
	if len(steps) != 2 {
		t.Fatalf("due passi in attesa: %v", steps)
	}
	e.sponsor.do("POST", "/api/v1/approvals/steps/"+steps[0]+"/decision", map[string]any{"decision": "approved", "comment": "ok"}, http.StatusNoContent)
	r := e.sponsor.doRaw("POST", "/api/v1/approvals/steps/"+steps[1]+"/decision", map[string]any{"decision": "approved", "comment": "ok"})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "budget_over_ceiling") {
		t.Fatalf("la seconda approvazione supera il plafond: %d %s", r.status, r.body)
	}
}

// Senza plafond impostato non c'è alcun controllo sul totale.
func TestBudgetWithoutCeilingNoCheck(t *testing.T) {
	e := newBudgetEnv(t, "bpl3")
	e.fy = e.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31"}, http.StatusCreated)["id"].(string)
	cat := e.categories()["CONS"]
	e.approvaBudget("Grande", cat, 900_000_000)
}

// Chiusura del periodo: l'area con budget approvati sul proprio nodo restituisce solo il non impegnato; lo stanziato
// resta pari all'impegnato, nessun residuo diventa negativo e l'annullamento riporta i numeri di prima.
func TestBudgetClosureKeepsCommitted(t *testing.T) {
	e := newBudgetEnv(t, "bchi2")
	period, _ := e.baseTree() // Sviluppo 150.000 €
	e.openPeriods(e.periods(e.fy))
	cat := e.categories()["CONS"]
	key, _ := e.requestWithUnit("Impegno su Sviluppo", e.dsv)
	b := e.newBudget(key, cat, 4_000_000, nil) // 40.000 € sul nodo di Sviluppo
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")

	pv := e.fin.do("GET", "/api/v1/budget/periods/"+period+"/close-preview", nil, http.StatusOK)
	var dev map[string]any
	for _, l := range pv["lines"].([]any) {
		if m := l.(map[string]any); m["label"] == "Sviluppo" {
			dev = m
		}
	}
	if dev == nil || i64(dev["committed_cents"]) != 4_000_000 || i64(dev["return_cents"]) != 11_000_000 {
		t.Fatalf("a Sviluppo torna solo il non impegnato (110.000): %v", dev)
	}
	before := e.tree(e.fin, period)
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/close", map[string]any{}, http.StatusOK)
	after := e.tree(e.fin, period)
	if i64(after["Sviluppo"]["allocated_cents"]) != 4_000_000 || i64(after["Sviluppo"]["residual_cents"]) != 0 {
		t.Fatalf("lo stanziato resta pari all'impegnato: %v", after["Sviluppo"])
	}
	for label, n := range after {
		if i64(n["residual_cents"]) < 0 {
			t.Fatalf("la chiusura non crea residui negativi: %s %v", label, n)
		}
	}
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/undo-close", nil, http.StatusOK)
	back := e.tree(e.fin, period)
	for label, n := range before {
		if i64(back[label]["allocated_cents"]) != i64(n["allocated_cents"]) || i64(back[label]["residual_cents"]) != i64(n["residual_cents"]) {
			t.Fatalf("l'annullamento riporta i numeri di prima: %s %v → %v", label, n, back[label])
		}
	}
}

// La chiusura dell'anno avvisa anche per le aree: ordini senza fattura e spese oltre il budget; e senza un riporto si annulla
// anche se l'anno dopo le aree hanno già i loro soldi.
func TestClosureWarnsOnAreasAndCanBeUndone(t *testing.T) {
	e := newBudgetEnv(t, "bclw")
	period, ids := e.baseTree()
	key, _ := e.approvedOnArea("App per i clienti", ids["dev"], 12_000_000)
	e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": key, "cost_category_id": e.categories()["CONS"], "kind": "committed", "source": "purchase_order",
		"source_ref": "PO-1", "supplier": "Alfa", "entry_date": "2026-03-10", "amount_cents": 16_000_000}, http.StatusCreated)
	pv := e.fin.do("GET", "/api/v1/budget/periods/"+period+"/close-preview", nil, http.StatusOK)
	for _, it := range pv["lines"].([]any) {
		l := it.(map[string]any)
		if l["label"] == "Sviluppo" && (i64(l["open_orders_cents"]) != 16_000_000 || i64(l["over_cents"]) != 1_000_000) {
			t.Fatalf("Sviluppo ha un ordine aperto da 160.000 e supera di 10.000 il suo budget: %v", l)
		}
	}
	if pv["open_commitments"] != float64(1) {
		t.Fatalf("un'area sola da guardare: %v", pv["open_commitments"])
	}
	next := e.periods(e.fiscalYear("2027", "2027-01-01", "2027-12-31", 50_000_000))
	e.openPeriods(e.periods(e.fy))
	e.openPeriods(next)
	e.alloc(e.fin, next[0]["id"].(string), next[0]["root_id"].(string), map[string]any{"org_unit_id": e.it, "amount_cents": 1_000_000}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/close", map[string]any{}, http.StatusOK)
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/undo-close", nil, http.StatusOK)
	if got := e.allocated(period, "Sviluppo"); got != 15_000_000 {
		t.Fatalf("la chiusura annullata riporta gli importi di prima: %d", got)
	}
}

// Un costo con data in un periodo chiuso è rifiutato: si riapre il periodo o si usa una data successiva.
func TestCostInClosedPeriodRejected(t *testing.T) {
	e := newBudgetEnv(t, "bcpc")
	period, _ := e.baseTree()
	e.openPeriods(e.periods(e.fy))
	cat := e.categories()["CONS"]
	key, _ := e.request("Fattura in ritardo")
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/close", map[string]any{}, http.StatusOK)
	costo := func(date string, want int) map[string]any {
		return e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": key, "cost_category_id": cat, "entry_date": date,
			"kind": "actual", "amount_cents": 100_000, "source": "invoice", "source_ref": "F-" + date, "description": "Fornitura"}, want)
	}
	if r := costo("2026-05-10", http.StatusUnprocessableEntity); !strings.Contains(fmt.Sprint(r), "cost_period_closed") {
		t.Fatalf("la voce in un periodo chiuso va rifiutata con cost_period_closed: %v", r)
	}
	costo("2027-05-10", http.StatusCreated)
}
