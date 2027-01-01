//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Prima di chiudere un periodo si leggono le decisioni che resterebbero a metà, e dopo non si prendono davvero più; il riporto già
// diviso nel periodo dopo dice da sé che la chiusura non si annulla.
func TestClosingPeriodNamesOpenDecisions(t *testing.T) {
	e := newBudgetEnv(t, "bcda")
	period, ids := e.baseTree()
	key, _ := e.request("Firma digitale")
	b := e.newBudget(key, e.categories()["CONS"], 5_000_000, map[string]any{"allocation_id": ids["dev"]})
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.approveTransfersAbove(1_000_000)
	tr := e.area.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": ids["dev"], "to_allocation_id": ids["inf"],
		"amount_cents": 2_000_000, "reason": "Server"}, http.StatusCreated)
	if tr["status"] != "pending" {
		t.Fatalf("lo spostamento aspetta un'approvazione: %v", tr)
	}
	open := func() (out []string) {
		for _, o := range asList(e.fin.do("GET", "/api/v1/budget/periods/"+period+"/close-preview", nil, http.StatusOK)["open_decisions"]) {
			m := asObj(o)
			out = append(out, fmt.Sprint(m["kind"], "|", m["work"], "|", m["place"], "|", m["towards"], "|", i64(m["amount_cents"])))
		}
		return out
	}
	want := []string{"budget|" + key + " Firma digitale|Sviluppo||5000000", "transfer||Sviluppo|Infrastruttura|2000000"}
	if got := open(); !slices.Equal(got, want) {
		t.Fatalf("decisioni ancora aperte: %q", got)
	}
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/close", map[string]any{}, http.StatusOK)
	for _, it := range asList(e.sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"]) {
		if m := asObj(it); m["stage"] == "Budget 2026 · v1" {
			e.sponsor.do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": "ok"}, http.StatusUnprocessableEntity)
			return
		}
	}
	t.Fatal("manca il budget da decidere")
}

func TestClosedPeriodSaysWhyItCannotBeUndone(t *testing.T) {
	e := newBudgetEnv(t, "bcnu")
	e.fin.do("PUT", "/api/v1/budget/settings", map[string]any{"period_granularity": "semester", "end_policy": "carry"}, http.StatusOK)
	ps := e.periods(e.fiscalYear("2027", "2027-01-01", "2027-12-31", 90_000_000))
	e.openPeriods(ps)
	first := "/api/v1/budget/periods/" + ps[0]["id"].(string)
	blocked := func() any {
		return asObj(asList(e.fin.do("GET", first+"/closures", nil, http.StatusOK)["items"])[0])["undo_blocked"]
	}
	e.fin.do("POST", first+"/close", map[string]any{"approve_carry": true}, http.StatusOK)
	if why := blocked(); why != "" {
		t.Fatalf("la chiusura si può ancora annullare: %v", why)
	}
	e.fin.do("PUT", "/api/v1/budget/allocations/"+ps[1]["root_id"].(string)+"/amount", map[string]any{"amount_cents": 95_000_000}, http.StatusOK)
	why := blocked()
	if r := e.fin.do("POST", first+"/undo-close", nil, http.StatusUnprocessableEntity); why == "" || r["code"] != why {
		t.Fatalf("il motivo detto prima è quello del rifiuto: %v, %v", why, r["code"])
	}
}

// Un'importazione dice che cosa si toglie annullandola; se un suo costo cade in un periodo chiuso non si annulla, come quel costo non si cambia.
func TestUndoingImportSaysWhatGoesAndKeepsClosedPeriods(t *testing.T) {
	e := newBudgetEnv(t, "bimu")
	period, _ := e.baseTree()
	key, _ := e.request("Portale")
	csv := "Data;Elemento;Importo;Categoria;Numero\n15/03/2026;" + key + ";1.234,56;CONS;F-1\n20/04/2026;" + key + ";500,00;CONS;F-2\n"
	run := e.fin.do("POST", "/api/v1/finance/imports", map[string]any{"file_name": "fatture.csv", "csv": csv, "mapping": map[string]any{
		"columns":     map[string]string{"Data": "entry_date", "Elemento": "element", "Importo": "amount", "Categoria": "category", "Numero": "source_ref"},
		"date_format": "GG/MM/AAAA", "decimal": ","}}, http.StatusCreated)
	path := "/api/v1/finance/imports/" + run["id"].(string)
	e.fin.do("POST", path+"/confirm", map[string]any{"csv": csv}, http.StatusOK)
	undo := func() map[string]any {
		return asObj(asObj(asList(e.fin.do("GET", "/api/v1/finance/imports", nil, http.StatusOK)["items"])[0])["undo"])
	}
	if u := undo(); i64(u["rows"]) != 2 || i64(u["amount_cents"]) != 173_456 || u["first_day"] != "2026-03-15" || u["last_day"] != "2026-04-20" || u["blocked"] != false {
		t.Fatalf("che cosa si toglie: %v", u)
	}
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/close", map[string]any{}, http.StatusOK)
	if u := undo(); u["blocked"] != true || len(asList(u["closed_periods"])) != 1 {
		t.Fatalf("il periodo chiuso si dice prima: %v", u)
	}
	if r := e.fin.do("POST", path+"/rollback", nil, http.StatusUnprocessableEntity); r["code"] != "validation.finance.import_period_closed" {
		t.Fatalf("costi di un periodo chiuso: %v", r)
	}
	entry := "/api/v1/finance/costs/" + asObj(asList(e.fin.do("GET", "/api/v1/finance/costs", nil, http.StatusOK)["items"])[0])["id"].(string)
	if r := e.fin.do("DELETE", entry, nil, http.StatusUnprocessableEntity); r["code"] != "validation.finance.cost_delete_period_closed" {
		t.Fatalf("neanche una voce sola si toglie: %v", r)
	}
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/undo-close", nil, http.StatusOK)
	e.fin.do("POST", path+"/rollback", nil, http.StatusOK)
}

// Prima di togliere una tariffa si legge quante ore cambiano costo e quante restano senza, con gli stessi numeri del ricalcolo vero.
func TestDeletingRateSaysWhichHoursChange(t *testing.T) {
	e := newBudgetEnv(t, "btar")
	period, _ := e.baseTree()
	key, _ := e.request("Portale")
	rate := func(body map[string]any) string {
		body["valid_from"] = "2026-01-01"
		return e.fin.do("POST", "/api/v1/finance/rates", body, http.StatusCreated)["id"].(string)
	}
	rate(map[string]any{"role_key": "backend", "hourly_cents": 5000})
	own := rate(map[string]any{"member_id": e.dev.member, "hourly_cents": 8000})
	for role, hours := range map[string]float64{"backend": 8, "pm": 2.5} {
		e.fin.do("POST", "/api/v1/finance/work-logs", map[string]any{"element": key, "member_id": e.dev.member, "work_date": "2026-03-10", "hours": hours, "role_key": role}, http.StatusCreated)
	}
	preview := func(rate string) string {
		p := e.fin.do("GET", "/api/v1/finance/work-logs/recompute?without_rate="+rate, nil, http.StatusOK)
		return fmt.Sprint(p["changed_hours"], " ", p["uncosted_hours"], " ", i64(p["before_cents"]), " ", i64(p["after_cents"]), " ", len(asList(p["closed_periods"])))
	}
	if got := preview(own); got != "8 2.5 84000 40000 0" {
		t.Fatalf("senza la tariffa personale: %s", got)
	}
	if got := preview(""); got != "0 0 0 0 0" {
		t.Fatalf("un ricalcolo senza novità non cambia niente: %s", got)
	}
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/close", map[string]any{}, http.StatusOK)
	if got := preview(own); !strings.HasSuffix(got, " 1") {
		t.Fatalf("il periodo già chiuso che cambia si dice: %s", got)
	}
	e.dev.do("GET", "/api/v1/finance/work-logs/recompute", nil, http.StatusForbidden)
	e.fin.do("DELETE", "/api/v1/finance/rates/"+own, nil, http.StatusNoContent)
	var after int64
	if err := e.d.Owner.QueryRow(context.Background(), `select coalesce(sum(amount_base_cents), 0) from cost_entries where tenant_id = $1 and source = 'work_log'`, e.tenantID).Scan(&after); err != nil || after != 40_000 {
		t.Fatalf("il costo vero dopo l'eliminazione è quello detto prima: %d, %v", after, err)
	}
}
