//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Chi firma vede se i soldi bastano al lavoro e non solo se ci sono: la stima, se l'importo sta sotto il minimo, quanto ha
// davvero il fondo che paga; su una versione successiva quanto è già speso, che cosa si aggiunge e perché.
func TestSignerSeesWhetherMoneyIsEnough(t *testing.T) {
	c := newClosingEnv(t)
	c.verifies(c.estimated, 9_500_000, 11_000_000)
	c.admin.do("POST", c.camp+"/close", map[string]any{"note": "La seduta è finita prima"}, http.StatusOK)
	c.ask(c.estimated, "send", 9_000_000, 0, http.StatusOK)
	review := func() map[string]any {
		t.Helper()
		return c.admin.do("GET", "/api/v1/approvals/steps/"+c.budgetStep(c.estimated)+"/budget", nil, http.StatusOK)
	}
	r := review()
	b := asObj(r["basis"])
	e, payer := asObj(b["estimate"]), asObj(b["payer"])
	if i64(b["amount_cents"]) != 9_000_000 || i64(asObj(r["decided"])["asked_cents"]) != 11_000_000 || i64(e["estimate_low_cents"]) != 9_500_000 ||
		e["estimate_check"] != "verified" || e["below_min"] != true || b["objection"] != nil {
		t.Fatalf("quanto si firma, quanto era chiesto e la stima: %v %v", b, r["decided"])
	}
	// Nel fondo ci sono 1.100.000 € e nessuno ne ha ancora presi: non la somma delle stime, non il budget di tutto l'anno.
	if payer["name"] != "Fondo progetti" || i64(payer["free_cents"]) != 110_000_000 || i64(payer["need_cents"]) != 9_000_000 {
		t.Fatalf("i soldi del fondo che paga: %v", payer)
	}
	if d := rowWith(c.admin.do("GET", "/api/v1/todo", nil, http.StatusOK)["decisions"], "element_key", c.estimated); d["approval_subject"] != "budget" || d["funded"] != nil || d["budget_cents"] != nil {
		t.Fatalf("la graduatoria non parla di un budget da firmare: %v", d)
	}
	first := asObj(r["budget"])["id"].(string)
	c.signBudget(c.estimated, first)
	c.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": c.estimated, "cost_category_id": c.cat, "source": "invoice",
		"entry_date": "2098-03-10", "amount_cents": 4_000_000}, http.StatusCreated)

	v2 := c.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": c.estimated, "fiscal_year_id": c.fy, "kind": "revised",
		"allocation_id": asObj(r["budget"])["allocation_id"], "note": "Il fornitore ha alzato il prezzo",
		"lines": []map[string]any{{"cost_category_id": c.cat, "amount_cents": 12_000_000}}}, http.StatusCreated)["id"].(string)
	c.fin.do("POST", "/api/v1/finance/budgets/"+v2+"/submit", nil, http.StatusOK)
	r = review()
	b = asObj(r["basis"])
	payer = asObj(b["payer"])
	if i64(b["amount_cents"]) != 12_000_000 || i64(b["spent_cents"]) != 4_000_000 || asObj(b["estimate"])["below_min"] != false ||
		i64(asObj(r["previous"])["total_cents"]) != 9_000_000 || asObj(r["budget"])["note"] != "Il fornitore ha alzato il prezzo" {
		t.Fatalf("quanto è già speso e perché cresce: %v", r)
	}
	if i64(payer["free_cents"]) != 101_000_000 || i64(payer["need_cents"]) != 3_000_000 {
		t.Fatalf("dal fondo si prende solo la differenza: %v", payer)
	}
}
