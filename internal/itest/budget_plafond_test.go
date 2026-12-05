package itest

import (
	"net/http"
	"strings"
	"testing"
)

// approvaBudget crea, invia e fa approvare dallo sponsor un budget senza area (la richiesta non ha un'unità).
func (e *budgetEnv) approvaBudget(title, cat string, amount int64) string {
	e.t.Helper()
	key, _ := e.request(title)
	b := e.nuovoBudget(key, cat, amount, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
	return key
}

// esercizioPiccolo crea l'esercizio 2026 con plafond 10.000 € (un solo passo di approvazione) e ne restituisce il periodo.
func (e *budgetEnv) esercizioPiccolo() string {
	e.t.Helper()
	e.fy = e.fiscalYear("2026", "2026-01-01", "2026-12-31", 1_000_000)
	return e.periods(e.fy)[0]["id"].(string)
}

// Il plafond dell'esercizio vale anche per i budget senza area: non si inviano né si approvano oltre il plafond, e
// l'albero mostra i budget approvati senza area con i totali dell'esercizio.
func TestBudgetPlafondEsercizio(t *testing.T) {
	e := newBudgetEnv(t, "bpla")
	period := e.esercizioPiccolo() // plafond 10.000 €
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
	b := e.nuovoBudget(key, cat, 500_000, nil) // 5.000 € su 4.000 disponibili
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
func TestBudgetPlafondAllApprovazione(t *testing.T) {
	e := newBudgetEnv(t, "bpl2")
	e.esercizioPiccolo()
	cat := e.categories()["CONS"]
	for _, title := range []string{"Uno", "Due"} {
		key, _ := e.request(title)
		b := e.nuovoBudget(key, cat, 600_000, nil) // 6.000 € ciascuno: da soli entrano, insieme no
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
func TestBudgetSenzaPlafondNessunControllo(t *testing.T) {
	e := newBudgetEnv(t, "bpl3")
	e.fy = e.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31"}, http.StatusCreated)["id"].(string)
	cat := e.categories()["CONS"]
	e.approvaBudget("Grande", cat, 900_000_000)
}

// Chiusura del periodo: l'area con budget approvati sul proprio nodo restituisce solo il non impegnato; lo stanziato
// resta pari all'impegnato, nessun residuo diventa negativo e l'annullamento riporta i numeri di prima.
func TestBudgetChiusuraTieneL_Impegnato(t *testing.T) {
	e := newBudgetEnv(t, "bchi2")
	period, _ := e.baseTree() // Sviluppo 150.000 €
	e.openPeriods(e.periods(e.fy))
	cat := e.categories()["CONS"]
	key, _ := e.richiestaConUnita("Impegno su Sviluppo", e.dsv)
	b := e.nuovoBudget(key, cat, 4_000_000, nil) // 40.000 € sul nodo di Sviluppo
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

// Un costo con data in un periodo chiuso si registra (la chiusura riguarda gli stanziamenti, non i costi) ma la
// risposta lo segnala col nome del periodo.
func TestCostoInPeriodoChiusoSiSegnala(t *testing.T) {
	e := newBudgetEnv(t, "bcpc")
	period, _ := e.baseTree()
	e.openPeriods(e.periods(e.fy))
	cat := e.categories()["CONS"]
	key, _ := e.request("Fattura in ritardo")
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/close", map[string]any{}, http.StatusOK)
	costo := func(date string) map[string]any {
		return e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": key, "cost_category_id": cat, "entry_date": date,
			"kind": "actual", "amount_cents": 100_000, "source": "invoice", "source_ref": "F-" + date, "description": "Fornitura"}, http.StatusCreated)
	}
	if c := costo("2026-05-10"); c["closed_period"] == nil || c["closed_period"] == "" {
		t.Fatalf("la voce in un periodo chiuso va segnalata: %v", c)
	}
	if c := costo("2027-05-10"); c["closed_period"] != nil {
		t.Fatalf("fuori dal periodo chiuso nessun avviso: %v", c)
	}
}
