//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
)

// inventedPhases è un processo del progetto con fasi che nessun altro chiama così: conta il significato, non il nome.
// Con gates il passaggio verso il lavoro ha quei controlli.
func inventedPhases(admin *user, gates ...map[string]any) {
	keys := make([]string, len(gates))
	for i, g := range gates {
		keys[i] = g["key"].(string)
	}
	phases := []map[string]any{
		{"name": "Semina", "category": "todo", "color": "#6B7280"},
		{"name": "Potatura", "category": "in_progress", "color": "#3550C8", "meaning": "planning"},
		{"name": "Raccolto", "category": "in_progress", "color": "#3550C8", "meaning": "execution"},
		{"name": "Dispensa", "category": "done", "color": "#1F2937"},
		{"name": "Gelata", "category": "cancelled", "color": "#6B7280", "off_path": true},
	}
	steps := []map[string]any{
		{"from": []string{"Semina"}, "to": "Potatura", "label": "Pota"},
		{"from": []string{"Potatura"}, "to": "Raccolto", "label": "Raccogli", "gates": keys},
		{"from": []string{"Raccolto"}, "to": "Dispensa", "label": "Riponi"},
		{"from": []string{"Semina", "Potatura", "Raccolto"}, "to": "Gelata", "label": "Abbandona"},
	}
	admin.do("PUT", "/api/v1/processes/project_standard/draft", map[string]any{"definition": map[string]any{"phases": phases, "initial": "Semina", "gates": gates, "transitions": steps}}, http.StatusOK)
	admin.do("POST", "/api/v1/processes/project_standard/publish", map[string]any{"notes": "Fasi nostre"}, http.StatusOK)
}

// planned è un progetto con il budget di prova (10.000 €) e una parte per ogni stima; zero = stima che manca.
func planned(t *testing.T, u *user, title string, estimates ...int64) (id, key string) {
	t.Helper()
	p := u.do("POST", "/api/v1/projects", map[string]any{"title": title, "template": "agile", "no_phases": true}, http.StatusCreated)
	id, key = p["id"].(string), p["key"].(string)
	for _, cents := range estimates {
		wp := u.do("POST", "/api/v1/projects/"+key+"/items", map[string]any{"kind": "work_package", "title": "Parte", "delivery_mode": "waterfall"}, http.StatusCreated)
		if cents > 0 {
			u.do("PUT", "/api/v1/plan-items/"+wp["key"].(string)+"/part", map[string]any{"estimate_cost_cents": cents}, http.StatusOK)
		}
	}
	return id, key
}

// startWarnings sono i testi sui soldi nella conferma del passaggio verso quella fase.
func startWarnings(u *user, id, to string) string {
	u.t.Helper()
	for _, tr := range asList(u.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["transitions"]) {
		if asObj(tr)["to"] != to {
			continue
		}
		var out []string
		for _, g := range asList(asObj(tr)["gates"]) {
			if k, _ := asObj(g)["key"].(string); strings.HasPrefix(k, "start_money_") {
				out = append(out, asObj(g)["message"].(string))
			}
		}
		return strings.Join(out, " ")
	}
	u.t.Fatalf("nessun passaggio verso %s", to)
	return ""
}

// Il costo del piano si legge accanto al budget in qualunque fase, con i nomi che l'organizzazione vuole; se il piano costa di più
// il semaforo non resta verde.
func TestPlanCostBesideBudgetInAnyPhase(t *testing.T) {
	e := newBudgetEnv(t, "ppm1")
	inventedPhases(e.admin)
	id, key := planned(t, e.admin, "Serra nuova", 700_000, 450_000, 0)
	numbers := func(u *user) map[string]any {
		return asObj(u.do("GET", "/api/v1/projects/"+key+"/overview", nil, http.StatusOK)["numbers"])
	}
	if n := numbers(e.admin); n["plan_money"] != nil {
		t.Fatalf("senza budget non c'è niente da confrontare: %v", n["plan_money"])
	}
	budgetApprovato(t, id)
	for _, phase := range []string{"", "Potatura", "Raccolto"} {
		if phase != "" {
			e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": phase}, http.StatusOK)
		}
		n := numbers(e.admin)
		m := asObj(n["plan_money"])
		if i64(m["cost_cents"]) != 1_150_000 || i64(m["approved_cents"]) != 1_000_000 || i64(m["missing_estimates"]) != 1 || i64(m["parts"]) != 3 {
			t.Fatalf("fase «%s»: %v", phase, m)
		}
		if !strings.Contains(jsonString(n["reasons"]), "plan_over_budget") || n["signal"] == "green" {
			t.Fatalf("fase «%s»: il semaforo dice che i soldi non bastano: %v %v", phase, n["signal"], n["reasons"])
		}
	}
	// Chi non vede il budget non riceve né le cifre né il motivo.
	if n := numbers(e.dev); n["budget_visible"] != false || n["plan_money"] != nil || strings.Contains(jsonString(n["reasons"]), "plan_over_budget") {
		t.Fatalf("chi non vede il budget: %v", n)
	}
	// Chiuso il lavoro non c'è più niente da confrontare.
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Dispensa", "comment": "Fatto"}, http.StatusOK)
	if n := numbers(e.admin); n["plan_money"] != nil {
		t.Fatalf("progetto finito: %v", n["plan_money"])
	}
}

// La conferma dell'avvio dice se i soldi bastano, nel processo di serie e in uno dalle fasi inventate, e non ferma.
func TestStartWarnsAboutMoney(t *testing.T) {
	e := newBudgetEnv(t, "ppm2")
	const over, missing, empty = "Il piano costa più del budget approvato.", "Manca la stima di una parte: il costo vero può essere più alto.",
		"Il piano è vuoto: non si può dire quanto costa il lavoro."
	check := func(title, start, want string, budget bool, estimates ...int64) string {
		t.Helper()
		id, _ := planned(t, e.admin, title, estimates...)
		if budget {
			budgetApprovato(t, id)
		}
		if got := startWarnings(e.admin, id, start); got != want {
			t.Errorf("%s: %q, atteso %q", title, got, want)
		}
		return id
	}
	id := check("Di serie oltre", "In esecuzione", over+" "+missing, true, 1_200_000, 0)
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusOK)
	check("Di serie dentro", "In esecuzione", "", true, 900_000)
	check("Di serie vuoto", "In esecuzione", empty, true)
	check("Di serie senza budget", "In esecuzione", "", false, 0)

	inventedPhases(e.admin)
	id = check("Fasi nostre", "Potatura", "", true, 1_200_000) // non è ancora il lavoro
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Potatura"}, http.StatusOK)
	if got := startWarnings(e.admin, id, "Raccolto"); got != over {
		t.Errorf("fasi nostre: %q", got)
	}
}

// Dove il processo ha già un controllo sul costo del piano l'avviso non lo ripete.
func TestStartDoesNotRepeatCostCheck(t *testing.T) {
	e := newBudgetEnv(t, "ppm3")
	inventedPhases(e.admin, map[string]any{"key": "costo", "name": "Il costo sta nel budget", "condition": "planned_cost: <= {approved_budget}", "message": "il costo supera il budget"})
	id, _ := planned(t, e.admin, "Con il controllo", 1_200_000)
	budgetApprovato(t, id)
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Potatura"}, http.StatusOK)
	if got := startWarnings(e.admin, id, "Raccolto"); got != "" {
		t.Fatalf("lo dice già il controllo: %q", got)
	}
}

// Chi sblocca i soldi a mano legge il piano accanto al budget e se il progetto è già partito. La spesa oltre lo sbloccato si
// registra lo stesso: lo sanno chi governa il budget e chi guida il progetto, una volta per ogni importo sbloccato.
func TestReleasingMoneyShowsPlanAndSpendBeyondIt(t *testing.T) {
	e := newBudgetEnv(t, "ppm4")
	inventedPhases(e.admin)
	e.admin.do("PUT", "/api/v1/projects/settings", map[string]any{"budget_tranches": true}, http.StatusOK)
	id, key := planned(t, e.pm, "Serra nuova", 1_200_000)
	budgetApprovato(t, id)
	path := "/api/v1/projects/" + key + "/tranches"
	seen := e.fin.do("GET", path, nil, http.StatusOK)
	check := asObj(seen["check"])
	if plan := asObj(check["plan"]); check["not_started"] != true || i64(plan["cost_cents"]) != 1_200_000 || i64(plan["approved_cents"]) != 1_000_000 {
		t.Fatalf("prima di sbloccare: %v", seen)
	}
	if e.pm.do("GET", path, nil, http.StatusOK)["check"] != nil {
		t.Fatal("chi non sblocca non ha niente da controllare")
	}
	e.fin.do("POST", path, map[string]any{"amount_cents": 300_000}, http.StatusCreated)
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Potatura"}, http.StatusOK)
	if c := asObj(e.fin.do("GET", path, nil, http.StatusOK)["check"]); c["not_started"] != true {
		t.Fatalf("la potatura è in corso ma non è ancora il lavoro: %v", c)
	}
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Raccolto"}, http.StatusOK)
	if c := asObj(e.fin.do("GET", path, nil, http.StatusOK)["check"]); c["not_started"] != false {
		t.Fatalf("il lavoro è partito: %v", c)
	}
	bill := func(cents int64, ref string) {
		t.Helper()
		e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": key, "cost_category_id": e.categories()["CONS"], "entry_date": "2026-05-10",
			"kind": "actual", "amount_cents": cents, "source": "invoice", "source_ref": ref, "description": "Fornitura"}, http.StatusCreated)
	}
	told := func(want int) {
		t.Helper()
		for _, u := range []*user{e.fin, e.pm} {
			if got := e.eventi(u, "beyond_unlocked"); len(got) != want {
				t.Fatalf("%s: avvisi %v, attesi %d", u.member, got, want)
			}
		}
	}
	bill(300_000, "F-1")
	told(0)
	bill(100_000, "F-2")
	told(1)
	bill(50_000, "F-3")
	told(1)
	if p := e.eventi(e.pm, "beyond_unlocked")[0]; p["key"] != key || i64(p["unlocked_cents"]) != 300_000 || i64(p["spent_cents"]) != 400_000 {
		t.Fatalf("l'avviso: %v", p)
	}
	for _, u := range []*user{e.fin, e.pm} {
		if tr := u.do("GET", path, nil, http.StatusOK); i64(tr["spent_cents"]) != 450_000 {
			t.Fatalf("la spesa accanto allo sbloccato: %v", tr)
		}
	}
	e.fin.do("POST", path, map[string]any{"amount_cents": 200_000}, http.StatusCreated)
	bill(100_000, "F-4") // 5.500 su 5.000: un altro importo sbloccato, un altro avviso
	told(2)
}
