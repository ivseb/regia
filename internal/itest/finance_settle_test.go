//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// invoice registra una spesa su un lavoro e restituisce il suo id.
func (e *budgetEnv) invoice(key, category, day string, cents int64) string {
	e.t.Helper()
	return e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": key, "cost_category_id": e.categories()[category], "source": "invoice",
		"entry_date": day, "amount_cents": cents}, http.StatusCreated)["id"].(string)
}

// canFinish aggiunge ai processi di richieste e progetti la chiusura diretta e la riapertura, che un'organizzazione può volere,
// e spegne la nascita del progetto dalla richiesta: chiudere saltando le fasi ne farebbe uno.
func (e *budgetEnv) canFinish() {
	e.t.Helper()
	for _, sql := range []string{
		`alter table process_versions disable trigger process_versions_immutable`,
		`update process_versions v set definition = jsonb_set(v.definition, '{transitions}', v.definition->'transitions' || (
			select jsonb_agg(jsonb_build_object('from', jsonb_build_array(x.a->>'name'), 'to', x.b->>'name'))
			from (select a, b from jsonb_array_elements(v.definition->'phases') a, jsonb_array_elements(v.definition->'phases') b
				where (a->>'category' = 'done') <> (b->>'category' = 'done')) x))
			from process_definitions p join element_types t on t.id = p.type_id
			where p.id = v.process_id and v.tenant_id = '` + e.tenantID + `' and t.key in ('business_request', 'project')`,
		`alter table process_versions enable trigger process_versions_immutable`,
		`insert into element_links (tenant_id, key, enabled) values ('` + e.tenantID + `', 'request_creates_project', false)`,
	} {
		if _, err := e.d.Owner.Exec(context.Background(), sql); err != nil {
			e.t.Fatal(err)
		}
	}
}

// finish porta un elemento nella fase conclusa del suo processo.
func (e *budgetEnv) finish(id string) { e.t.Helper(); e.moveTo(id, e.donePhase(id)) }

// donePhase è il nome della fase conclusa del processo di un elemento.
func (e *budgetEnv) donePhase(id string) string {
	e.t.Helper()
	var name string
	if err := e.d.Owner.QueryRow(context.Background(), `select o.name from elements e join options now on now.id = e.state_id
		join options o on o.option_set_id = now.option_set_id and not o.archived and o.category = 'done' where e.id = $1 order by o.ordinal limit 1`, id).Scan(&name); err != nil {
		e.t.Fatal(err)
	}
	return name
}

// areaIs controlla quanto risulta approvato e usato nell'area Sviluppo e nell'anno.
func (e *budgetEnv) areaIs(period, what string, approved, used int64) {
	e.t.Helper()
	n := e.nodeOf(period, "Sviluppo")
	if i64(n["approved_cents"]) != approved || i64(n["committed_cents"]) != used || e.yearApproved() != approved {
		e.t.Fatalf("%s: approvato %v, usato %v, anno %d; attesi %d e %d", what, n["approved_cents"], n["committed_cents"], e.yearApproved(), approved, used)
	}
}

// Un lavoro finito lascia all'area ciò che non ha usato; una fattura arrivata dopo riprende la sua parte, e se il lavoro
// riparte i soldi tornano suoi, ma solo se nel frattempo non li ha presi un altro.
func TestSettledWorkReturnsTheUnusedMoney(t *testing.T) {
	e := newBudgetEnv(t, "bset")
	e.canFinish()
	period, ids := e.baseTree() // Sviluppo 150.000 €
	key, id := e.approvedOnArea("App per i clienti", ids["dev"], 12_000_000)
	e.invoice(key, "CONS", "2026-03-10", 7_000_000)
	start := e.statusOf(key)
	e.areaIs(period, "prima", 12_000_000, 12_000_000)
	e.finish(id)
	e.areaIs(period, "finito", 7_000_000, 7_000_000)
	totals := e.fin.do("GET", "/api/v1/demand/requests/"+key+"/finance", nil, http.StatusOK)
	if i64(totals["approved_cents"]) != 7_000_000 || i64(totals["returned_cents"]) != 5_000_000 || totals["overrun_cents"] != nil {
		t.Fatalf("la richiesta dice quanto è tornato: %v", totals)
	}

	late := e.invoice(key, "CONS", "2026-04-10", 2_000_000)
	e.areaIs(period, "fattura arrivata dopo", 9_000_000, 9_000_000)
	other := e.invoice(key, "LIC", "2026-04-12", 1_000_000)
	e.areaIs(period, "fattura di un'altra categoria", 10_000_000, 10_000_000)
	e.fin.do("DELETE", "/api/v1/finance/costs/"+other, nil, http.StatusNoContent)
	e.fin.do("DELETE", "/api/v1/finance/costs/"+late, nil, http.StatusNoContent)
	e.areaIs(period, "fatture tolte", 7_000_000, 7_000_000)

	e.moveTo(id, start)
	e.areaIs(period, "ripartito", 12_000_000, 12_000_000)
	e.finish(id)
	e.areaIs(period, "finito di nuovo", 7_000_000, 7_000_000)
	e.approvedOnArea("Portale agenti", ids["dev"], 8_000_000)
	e.areaIs(period, "l'altro lavoro li prende", 15_000_000, 15_000_000)
	e.moveTo(id, start)
	e.areaIs(period, "ripartito senza più soldi", 15_000_000, 15_000_000)
}

// Finché il progetto lavora la richiesta chiusa non lascia niente: il lavoro è finito quando lo sono tutti e due.
func TestSettledWorkWaitsForTheProject(t *testing.T) {
	e := newBudgetEnv(t, "bsep")
	e.canFinish()
	period, ids := e.baseTree()
	_, reqID, _, prjID, _ := e.returnPair("App per i clienti", period, ids["dev"])
	ctx := context.Background()
	b := e.newBudget(reqID, e.categories()["CONS"], 9_000_000, map[string]any{"allocation_id": ids["dev"]})
	if _, err := e.d.Owner.Exec(ctx, `update budgets set status = 'approved', approved_at = now() where id = $1`, b["id"]); err != nil {
		t.Fatal(err)
	}
	before := i64(e.nodeOf(period, "Sviluppo")["approved_cents"])
	e.finish(reqID)
	if got := i64(e.nodeOf(period, "Sviluppo")["approved_cents"]); got != before {
		t.Fatalf("il progetto è aperto: l'area ha ancora %d approvati, non %d", before, got)
	}
	e.finish(prjID)
	if n := e.nodeOf(period, "Sviluppo"); i64(n["approved_cents"]) != 0 || i64(n["reserve_cents"]) != 15_000_000 {
		t.Fatalf("finito anche il progetto torna tutto: %v", n)
	}
}

// Quanto torna si toglie alle categorie che hanno speso meno, al centesimo; un anno chiuso non si tocca, e da un lavoro finito
// non si spostano più soldi.
func TestSettledWorkSplitsByCategory(t *testing.T) {
	e := newBudgetEnv(t, "bsec")
	e.canFinish()
	_, ids := e.baseTree()
	key, id := e.request("App per i clienti")
	cats := e.categories()
	b := e.newBudget(key, cats["CONS"], 1_000_001, map[string]any{"allocation_id": ids["dev"]})
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.d.Owner.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into budget_lines (tenant_id, budget_id, cost_category_id, period, amount_cents)
		select tenant_id, id, $2, m, 333_333 from budgets, unnest(array['2026-02-01', '2026-05-01', '2026-08-01']::date[]) m where id = $1`, b["id"], cats["LIC"])
	exec(`update budgets set status = 'approved', approved_at = now() where id = $1`, b["id"])
	e.invoice(key, "CONS", "2026-03-10", 1_200_000)
	e.invoice(key, "LIC", "2026-03-10", 100_000)
	e.finish(id)
	lines := e.fin.do("GET", "/api/v1/finance/budgets/"+b["id"].(string), nil, http.StatusOK)["lines"].([]any)
	var sum int64
	var from string
	for _, it := range lines {
		l := it.(map[string]any)
		sum += i64(l["effective_cents"])
		if l["cost_category_id"] == cats["CONS"] && i64(l["effective_cents"]) != 1_000_001 {
			t.Fatalf("la categoria che ha speso tutto non lascia niente: %v", l)
		}
		from = l["id"].(string)
	}
	if sum != 1_300_000 {
		t.Fatalf("resta quanto è stato usato, al centesimo: %d", sum)
	}
	_, other := e.approvedOnArea("Portale agenti", ids["dev"], 1_000_000)
	ob := e.fin.do("GET", "/api/v1/finance/budgets?element="+other, nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["id"].(string)
	to := e.fin.do("GET", "/api/v1/finance/budgets/"+ob, nil, http.StatusOK)["lines"].([]any)[0].(map[string]any)["id"]
	e.fin.do("POST", "/api/v1/finance/transfers", map[string]any{"from_line_id": from, "to_line_id": to, "amount_cents": 1000, "reason": "Prova"}, http.StatusUnprocessableEntity)

	exec(`update fiscal_years set status = 'closed' where id = $1`, e.fy)
	exec(`select budget_return_unused($1)`, id)
	exec(`insert into cost_entries (tenant_id, element_id, cost_category_id, source, kind, entry_date, amount_cents, currency, amount_base_cents)
		select tenant_id, element_id, cost_category_id, source, kind, entry_date, 50_000, currency, 50_000 from cost_entries where element_id = $1 limit 1`, id)
	var kept int64
	if err := e.d.Owner.QueryRow(ctx, `select sum(budget_line_effective(id, amount_cents)) from budget_lines where budget_id = $1`, b["id"]).Scan(&kept); err != nil || kept != 1_300_000 {
		t.Fatalf("un anno chiuso non si tocca: %d %v", kept, err)
	}
}

// Un budget approvato quando il lavoro è già finito copre ciò che è speso, nel periodo dell'area, e lascia subito il resto;
// chi approva non vede la finanza, e il conto torna lo stesso.
func TestSettledWorkBudgetApprovedAfterwards(t *testing.T) {
	e := newBudgetEnv(t, "bsea")
	e.canFinish()
	period, ids := e.baseTree()
	key, id := e.request("App per i clienti")
	e.finish(id)
	e.invoice(key, "CONS", "2026-03-10", 1_000_000)
	b := e.newBudget(key, e.categories()["CONS"], 3_000_000, map[string]any{"allocation_id": ids["dev"]})
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
	if n := e.nodeOf(period, "Sviluppo"); i64(n["approved_cents"]) != 1_000_000 || i64(n["committed_cents"]) != 1_000_000 {
		t.Fatalf("all'area resta solo ciò che è speso: %v", n)
	}
}
