package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Un solo budget: il nodo da cui attinge il budget di una richiesta si propone dall'unità richiedente
// (il suo nodo, o quello della prima unità sopra che ne ha uno). I budget approvati o già collegati restano com'erano.

// richiestaConUnita crea una richiesta e le assegna l'unità richiedente (vuota = nessuna).
func (e *budgetEnv) richiestaConUnita(title, unit string) (key, id string) {
	e.t.Helper()
	key, id = e.request(title)
	if unit != "" {
		if _, err := e.d.Owner.Exec(context.Background(), `update ext_demand set requesting_unit_id = $2 where element_id = $1`, id, unit); err != nil {
			e.t.Fatal(err)
		}
	}
	return key, id
}

func (e *budgetEnv) nuovoBudget(key, cat string, amount int64, extra map[string]any) map[string]any {
	e.t.Helper()
	body := map[string]any{"element": key, "fiscal_year_id": e.fy, "lines": []map[string]any{{"cost_category_id": cat, "amount_cents": amount}}}
	for k, v := range extra {
		body[k] = v
	}
	return e.fin.do("POST", "/api/v1/finance/budgets", body, http.StatusCreated)
}

func (e *budgetEnv) opzioni(budgetID string) map[string]any {
	e.t.Helper()
	return e.fin.do("GET", "/api/v1/budget/element-allocations?budget_id="+budgetID, nil, http.StatusOK)
}

// Unità con un nodo: il budget nuovo si collega al suo nodo, lo dichiara, impegna all'approvazione e si può cambiare.
func TestBudgetPropostaUnitaConNodo(t *testing.T) {
	e := newBudgetEnv(t, "bprp")
	period, ids := e.baseTree()
	cat := e.categories()["CONS"]
	key, _ := e.richiestaConUnita("Portale con unità", e.dsv)

	b := e.nuovoBudget(key, cat, 1_000_000, nil)
	if b["allocation_id"] != ids["dev"] || b["allocation_auto"] != true {
		t.Fatalf("il nodo dell'unità richiedente non è proposto: %v", b)
	}
	// Le opzioni lo dicono: nodo di unità, proposto, collegamento automatico.
	r := e.opzioni(b["id"].(string))
	if r["linked_id"] != ids["dev"] || r["auto"] != true || r["auto_reason"] != "" {
		t.Fatalf("opzioni: %v", r)
	}
	var found map[string]any
	for _, o := range r["items"].([]any) {
		if m := o.(map[string]any); m["id"] == ids["dev"] {
			found = m
		}
	}
	if found == nil || found["kind"] != "unit" || found["label"] != "Sviluppo" || found["proposed"] != true || i64(found["available_cents"]) != 15_000_000 {
		t.Fatalf("opzione del nodo: %v", found)
	}
	// Invio e approvazione: l'impegno compare sul nodo dell'unità e in quello sopra.
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
	if n := e.tree(e.fin, period)["Sviluppo"]; i64(n["committed_cents"]) != 1_000_000 || i64(n["residual_cents"]) != 14_000_000 {
		t.Fatalf("impegno sul nodo dell'unità: %v", n)
	}
	if n := e.tree(e.fin, period)["Direzione IT"]; i64(n["committed_cents"]) != 1_000_000 {
		t.Fatalf("impegno del nodo sopra: %v", n)
	}

	// Una scelta a mano cambia il collegamento e non è più «automatico»; scollegare non si vede riproporre.
	key2, _ := e.richiestaConUnita("Altro portale", e.dsv)
	b2 := e.nuovoBudget(key2, cat, 500_000, nil)
	if b2["allocation_id"] != ids["dev"] {
		t.Fatalf("proposta: %v", b2)
	}
	e.fin.do("PUT", "/api/v1/finance/budgets/"+b2["id"].(string)+"/allocation", map[string]any{"allocation_id": ids["inf"]}, http.StatusOK)
	if r := e.opzioni(b2["id"].(string)); r["linked_id"] != ids["inf"] || r["auto"] != false {
		t.Fatalf("dopo il cambio a mano: %v", r)
	}
	e.fin.do("PUT", "/api/v1/finance/budgets/"+b2["id"].(string)+"/allocation", map[string]any{"allocation_id": nil}, http.StatusOK)
	// Scollegato a mano: l'unità ha un nodo, quindi senza nodo l'invio è rifiutato (non si ripropone da solo).
	if r := e.fin.doRaw("POST", "/api/v1/finance/budgets/"+b2["id"].(string)+"/submit", nil); r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "budget_needs_allocation") {
		t.Fatalf("scollegato a mano, l'invio senza nodo va rifiutato: %d %s", r.status, r.body)
	}
	// Ricollegato, parte.
	e.fin.do("PUT", "/api/v1/finance/budgets/"+b2["id"].(string)+"/allocation", map[string]any{"allocation_id": ids["dev"]}, http.StatusOK)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b2["id"].(string)+"/submit", nil, http.StatusOK)
}

// Unità senza nodo ma con un'unità sopra che ne ha uno: si propone quello dell'antenato.
func TestBudgetPropostaAntenato(t *testing.T) {
	e := newBudgetEnv(t, "bpra")
	_, ids := e.baseTree()
	cat := e.categories()["CONS"]
	figlia := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Qualità", "code": "IT-QA", "kind": "cost_center", "parent_id": e.dsv}, http.StatusCreated)["id"].(string)
	key, _ := e.richiestaConUnita("Portale di unità senza nodo", figlia)
	b := e.nuovoBudget(key, cat, 1_000_000, nil)
	if b["allocation_id"] != ids["dev"] || b["allocation_auto"] != true {
		t.Fatalf("manca la proposta dall'antenato: %v", b)
	}
}

// Nessun nodo adatto o nessuna unità: resta la scelta a mano, con il perché.
func TestBudgetPropostaNessunNodo(t *testing.T) {
	e := newBudgetEnv(t, "bprn")
	e.baseTree()
	cat := e.categories()["CONS"]
	legale := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Legale", "code": "LEG", "kind": "business_unit"}, http.StatusCreated)["id"].(string)

	key, _ := e.richiestaConUnita("Richiesta senza nodo", legale)
	b := e.nuovoBudget(key, cat, 1_000_000, nil)
	if b["allocation_id"] != nil || b["allocation_auto"] != false {
		t.Fatalf("senza nodo adatto non si collega: %v", b)
	}
	if r := e.opzioni(b["id"].(string)); r["auto_reason"] != "no_node" {
		t.Fatalf("motivo atteso no_node: %v", r)
	}

	key2, _ := e.richiestaConUnita("Richiesta senza unità", "")
	b2 := e.nuovoBudget(key2, cat, 1_000_000, nil)
	if b2["allocation_id"] != nil {
		t.Fatalf("senza unità non si collega: %v", b2)
	}
	if r := e.opzioni(b2["id"].(string)); r["auto_reason"] != "no_unit" {
		t.Fatalf("motivo atteso no_unit: %v", r)
	}
}

// I budget già approvati e quelli con un nodo scelto a mano non si spostano; se il budget non ci sta nel nodo proposto
// l'invio è rifiutato.
func TestBudgetPropostaNonSposta(t *testing.T) {
	e := newBudgetEnv(t, "bprs")
	period, ids := e.baseTree()
	cat := e.categories()["CONS"]

	// Approvato senza nodo (la richiesta non aveva ancora l'unità): poi l'unità arriva, il budget non cambia.
	key, id := e.richiestaConUnita("Già approvata", "")
	b := e.nuovoBudget(key, cat, 1_000_000, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
	if _, err := e.d.Owner.Exec(context.Background(), `update ext_demand set requesting_unit_id = $2 where element_id = $1`, id, e.dsv); err != nil {
		t.Fatal(err)
	}
	r := e.opzioni(b["id"].(string))
	if r["linked_id"] != nil {
		t.Fatalf("un budget approvato non si ricollega: %v", r)
	}
	if n := e.tree(e.fin, period)["Sviluppo"]; i64(n["committed_cents"]) != 0 {
		t.Fatalf("nulla impegnato sul nodo: %v", n)
	}

	// Con un nodo scelto a mano (quello del progetto) la proposta non lo tocca.
	key2, id2 := e.richiestaConUnita("Con il suo nodo", e.dsv)
	proj := e.alloc(e.dev, period, ids["dev"], map[string]any{"element_id": id2, "amount_cents": 3_000_000}, http.StatusCreated)["id"].(string)
	b2 := e.nuovoBudget(key2, cat, 1_000_000, map[string]any{"allocation_id": proj})
	if b2["allocation_id"] != proj || b2["allocation_auto"] != false {
		t.Fatalf("il nodo scelto a mano resta: %v", b2)
	}
	sent := e.fin.do("POST", "/api/v1/finance/budgets/"+b2["id"].(string)+"/submit", nil, http.StatusOK)
	if sent["allocation_id"] != proj {
		t.Fatalf("all'invio resta il nodo scelto: %v", sent)
	}

	// Un budget che non sta nel residuo del nodo proposto: l'invio è rifiutato e il nodo resta (prima si scollegava
	// e il budget proseguiva fuori dai tetti: simulazione Voltaria, B1).
	key3, _ := e.richiestaConUnita("Troppo grande per il nodo", e.dsv)
	b3 := e.nuovoBudget(key3, cat, 90_000_000, nil)
	if b3["allocation_id"] != ids["dev"] {
		t.Fatalf("proposta alla creazione: %v", b3)
	}
	e.fin.do("POST", "/api/v1/finance/budgets/"+b3["id"].(string)+"/submit", nil, http.StatusUnprocessableEntity)
	if after := e.fin.do("GET", "/api/v1/finance/budgets/"+b3["id"].(string), nil, http.StatusOK); after["allocation_id"] != ids["dev"] || after["status"] != "draft" {
		t.Fatalf("resta in bozza sul nodo proposto: %v", after)
	}
}
