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

// stepNotices sono gli avvisi che la conferma di un passaggio mostra prima del clic.
func (e *budgetEnv) stepNotices(id, phase string) string {
	e.t.Helper()
	var out []string
	for _, it := range asList(e.admin.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["transitions"]) {
		if tr := asObj(it); tr["to"] == phase {
			for _, g := range asList(tr["gates"]) {
				if m := asObj(g); m["warning"] == true {
					out = append(out, m["message"].(string))
				}
			}
			return strings.Join(out, "\n")
		}
	}
	e.t.Fatalf("manca il passaggio a %q", phase)
	return ""
}

func (e *budgetEnv) says(what, got string, want ...string) {
	e.t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			e.t.Fatalf("%s: manca %q in:\n%s", what, w, got)
		}
	}
}

func (e *budgetEnv) lostNotices(u *user) (out []string) {
	e.t.Helper()
	for _, it := range asList(u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		n := asObj(it)
		if p := asObj(n["payload"]); n["kind"] == "budget" && p["event"] == "budget_lost" {
			out = append(out, fmt.Sprint(n["element_key"], " ", i64(p["amount_cents"])))
		}
	}
	return out
}

// Annullare dice quanti soldi tornano liberi e che cosa si ritira; ripartire dice quanti non ci sono più, a chi lo fa e a chi
// segue il lavoro. «Correggi la fase» fa lo stesso.
func TestCancellingSaysWhatHappensToTheMoney(t *testing.T) {
	e := newBudgetEnv(t, "brna")
	period, ids := e.baseTree() // Sviluppo 150.000 €
	key, id := e.approvedOnArea("App per i clienti", ids["dev"], 12_000_000)
	e.invoice(key, "CONS", "2026-03-10", 2_000_000)
	e.says("annullare", e.stepNotices(id, "Ritirata"), "100.000 € del suo budget approvato tornano liberi")
	start := e.statusOf(key)
	e.moveTo(id, "Ritirata")
	if got := e.stepNotices(id, start); got != "" {
		t.Fatalf("i soldi ci sono ancora, non c'è niente da dire: %s", got)
	}
	correct := func(to string) {
		t.Helper()
		e.admin.do("POST", "/api/v1/elements/"+key+"/correct-phase", map[string]any{"to": to, "reason": "Era un errore"}, http.StatusOK)
	}
	correct(start)
	e.areaIs(period, "ripresa con la correzione", 12_000_000, 12_000_000)

	e.moveTo(id, "Ritirata")
	e.approvedOnArea("Portale agenti", ids["dev"], 10_000_000)
	lost := "120.000 € del suo budget non sono più disponibili"
	e.says("ripartire", e.stepNotices(id, start), lost)
	e.says("correggere", jsonString(e.admin.do("GET", "/api/v1/elements/"+key+"/correct-phase", nil, http.StatusOK)["effects"]), lost)
	e.areaIs(period, "guardare non cambia niente", 10_000_000, 12_000_000)
	correct(start)
	e.areaIs(period, "ripartita senza più soldi", 10_000_000, 12_000_000)
	if got := e.lostNotices(e.admin); !slices.Equal(got, []string{key + " 12000000"}) {
		t.Fatalf("chi lo fa ripartire lo sa: %v", got)
	}
}

func TestCancellingSaysWhichDecisionsAreWithdrawn(t *testing.T) {
	e := newBudgetEnv(t, "brnp")
	e.baseTree()
	key, id := e.request("App per i clienti")
	b := e.newBudget(key, e.categories()["CONS"], 1_000_000, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.says("annullare", e.stepNotices(id, "Ritirata"), "Si ritira il suo budget di 10.000 € in attesa di approvazione")
}

// Chiudere un progetto dice quali pacchetti restano aperti e quanti soldi tornano; annullarlo, anche quale richiesta resta dov'è.
func TestClosingProjectSaysWhatStaysOpen(t *testing.T) {
	e := newBudgetEnv(t, "brnc")
	e.canFinish()
	period, ids := e.baseTree()
	reqKey, reqID, prjKey, prjID, _ := e.returnPair("App per i clienti", period, ids["dev"])
	b := e.newBudget(reqID, e.categories()["CONS"], 9_000_000, map[string]any{"allocation_id": ids["dev"]})
	for _, sql := range []string{
		`update budgets set status = 'approved', approved_at = now() where id = '` + b["id"].(string) + `'`,
		`update project_requests set carries_request_scope = true where project_id = '` + prjID + `'`,
	} {
		if _, err := e.d.Owner.Exec(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
	wp := e.admin.do("POST", "/api/v1/projects/"+prjKey+"/items", map[string]any{"kind": "work_package", "title": "Foto dei sinistri", "delivery_mode": "waterfall"}, http.StatusCreated)
	wpKey, _ := wp["key"].(string)
	open := "Un work package resta aperto: " + wpKey + "."
	e.says("chiudere", e.stepNotices(prjID, e.donePhase(prjID)), open, "90.000 € del suo budget non sono stati spesi", "appena è finito anche "+reqKey)
	got := e.stepNotices(prjID, "Annullato")
	e.says("annullare", got, open, reqKey+" («In esecuzione») resta in questa fase")
	if _, err := e.d.Owner.Exec(context.Background(), `update elements e set state_id = o.id from options now, options o
		where e.id = $1 and now.id = e.state_id and o.option_set_id = now.option_set_id and o.name = 'Inviata'`, reqID); err != nil {
		t.Fatal(err)
	}
	e.says("annullare la richiesta", e.stepNotices(reqID, "Ritirata"), "90.000 € del suo budget approvato tornano liberi", prjKey)
}
