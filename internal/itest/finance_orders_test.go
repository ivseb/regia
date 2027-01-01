//go:build devtools

package itest

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// orderEnv ha una richiesta con 330.000 € approvati e un ordine da 200.000 €.
type orderEnv struct {
	*budgetEnv
	key, order string
}

func newOrderEnv(t *testing.T, slug string) *orderEnv {
	t.Helper()
	e := &orderEnv{budgetEnv: newBudgetEnv(t, slug)}
	e.baseTree()
	e.key, _ = e.request("App per i clienti")
	b := e.newBudget(e.key, e.categories()["CONS"], 33_000_000, nil)
	if _, err := e.d.Owner.Exec(context.Background(), `update budgets set status = 'approved', approved_at = now() where id = $1`, b["id"]); err != nil {
		t.Fatal(err)
	}
	e.order = e.cost(map[string]any{"source": "purchase_order", "source_ref": "PO-7", "supplier": "Studio Alfa", "amount_cents": 20_000_000}, http.StatusCreated)["id"].(string)
	return e
}

func (e *orderEnv) cost(over map[string]any, want int) map[string]any {
	e.t.Helper()
	body := map[string]any{"entry_date": "2026-03-10", "source": "invoice"}
	if over["order_id"] == nil {
		body["element"], body["cost_category_id"] = e.key, e.categories()["CONS"]
	}
	for k, v := range over {
		body[k] = v
	}
	return e.fin.do("POST", "/api/v1/finance/costs", body, want)
}

// totals controlla speso e ordinato della richiesta.
func (e *orderEnv) totals(what string, spent, ordered int64) {
	e.t.Helper()
	p := e.fin.do("GET", "/api/v1/finance/costs?element="+e.key, nil, http.StatusOK)
	if i64(p["actual_base_cents"]) != spent || i64(p["committed_base_cents"]) != ordered {
		e.t.Fatalf("%s: speso %d, ordinato %d; attesi %d e %d", what, i64(p["actual_base_cents"]), i64(p["committed_base_cents"]), spent, ordered)
	}
	var s, c int64
	if err := e.d.Owner.QueryRow(context.Background(), `select coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint,
		coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint
		from cost_rollups r join elements e on e.tenant_id = r.tenant_id and e.id = r.element_id where r.tenant_id = $1 and e.ref = $2`, e.tenantID, e.key).Scan(&s, &c); err != nil {
		e.t.Fatal(err)
	}
	if s != spent || c != ordered {
		e.t.Fatalf("%s, aggregati: speso %d, ordinato %d; attesi %d e %d", what, s, c, spent, ordered)
	}
}

// Una fattura scala il suo ordine: gli stessi soldi non si contano due volte e non nasce uno sforamento che non c'è.
func TestInvoiceDrawsItsOrder(t *testing.T) {
	e := newOrderEnv(t, "ordi")
	e.totals("solo l'ordine", 0, 20_000_000)
	inv := e.cost(map[string]any{"order_id": e.order, "source_ref": "12/2026", "amount_cents": 12_000_000}, http.StatusCreated)
	if inv["element_key"] != e.key || inv["supplier"] != "Studio Alfa" || inv["order_ref"] != "PO-7" || inv["budget_overrun"] != nil {
		t.Fatalf("la fattura prende dall'ordine ciò che manca: %v", inv)
	}
	e.totals("prima fattura", 12_000_000, 8_000_000)
	second := e.cost(map[string]any{"order_id": e.order, "source_ref": "13/2026", "amount_cents": 8_000_000}, http.StatusCreated)
	if second["budget_overrun"] != nil {
		t.Fatalf("sforamento che non c'è: %v", second["budget_overrun"])
	}
	e.totals("ordine tutto fatturato", 20_000_000, 0)
	url := "/api/v1/finance/costs/" + second["id"].(string)
	body := map[string]any{"order_id": e.order, "entry_date": "2026-03-10", "source_ref": "13/2026", "amount_cents": 9_000_000}
	e.fin.do("PUT", url, body, http.StatusOK)
	e.totals("fattura oltre l'ordine", 21_000_000, 0)
	body["order_id"], body["element"], body["cost_category_id"] = nil, e.key, e.categories()["CONS"]
	e.fin.do("PUT", url, body, http.StatusOK)
	e.totals("fattura staccata dall'ordine", 21_000_000, 8_000_000)
	e.fin.do("DELETE", "/api/v1/finance/costs/"+inv["id"].(string), nil, http.StatusNoContent)
	e.totals("fattura eliminata", 9_000_000, 20_000_000)
	e.fin.do("DELETE", url, nil, http.StatusNoContent)
	e.fin.do("DELETE", "/api/v1/finance/costs/"+e.order, nil, http.StatusNoContent)
	e.totals("tutto eliminato", 0, 0)
}

// Un ordine in dollari si salda in dollari: il cambio diverso delle fatture non lascia aperta una parte che nessuno fatturerà.
func TestForeignOrderIsDrawnInItsCurrency(t *testing.T) {
	e := newOrderEnv(t, "ordv")
	for day, rate := range map[string]float64{"2026-01-01": 0.9, "2026-04-01": 0.8} {
		e.fin.do("PUT", "/api/v1/finance/exchange-rates", map[string]any{"currency": "USD", "valid_on": day, "rate_to_base": rate}, http.StatusOK)
	}
	usd := e.cost(map[string]any{"source": "purchase_order", "source_ref": "PO-8", "supplier": "Beta", "amount_cents": 1_000_000, "currency": "USD"}, http.StatusCreated)["id"].(string)
	e.totals("due ordini", 0, 20_900_000)
	first := e.cost(map[string]any{"order_id": usd, "source_ref": "1", "amount_cents": 400_000, "currency": "USD", "entry_date": "2026-04-10"}, http.StatusCreated)["id"].(string)
	e.totals("prima fattura, a un cambio più basso", 320_000, 20_540_000)
	e.cost(map[string]any{"order_id": usd, "source_ref": "2", "amount_cents": 600_000, "currency": "USD", "entry_date": "2026-04-20"}, http.StatusCreated)
	e.totals("ordine in dollari tutto fatturato", 800_000, 20_000_000)
	e.fin.do("PUT", "/api/v1/finance/costs/"+usd, map[string]any{"element": e.key, "cost_category_id": e.categories()["CONS"], "source_ref": "PO-8", "supplier": "Beta",
		"amount_cents": 1_500_000, "currency": "USD", "entry_date": "2026-04-05"}, http.StatusOK)
	e.totals("ordine cresciuto e spostato a un altro cambio", 800_000, 20_400_000)
	e.fin.do("DELETE", "/api/v1/finance/costs/"+first, nil, http.StatusNoContent)
	e.totals("prima fattura eliminata", 480_000, 20_720_000)
	e.cost(map[string]any{"order_id": usd, "source_ref": "3", "amount_cents": 100_000}, http.StatusCreated)
	e.totals("una fattura in euro vale il suo importo", 580_000, 20_620_000)
}

// Un ordine chiuso libera ciò che resta e non riceve altre fatture; le liste separano ordini aperti e spese senza ordine.
func TestOrderCloseAndLists(t *testing.T) {
	e := newOrderEnv(t, "ordc")
	inv := e.cost(map[string]any{"order_id": e.order, "source_ref": "1", "amount_cents": 5_000_000}, http.StatusCreated)
	loose := e.cost(map[string]any{"source_ref": "1", "supplier": "Beta", "amount_cents": 1_000_000}, http.StatusCreated)
	e.cost(map[string]any{"source_ref": "1", "supplier": "beta", "amount_cents": 1_000_000}, http.StatusUnprocessableEntity)
	list := func(q string, ids ...any) {
		t.Helper()
		items := e.fin.do("GET", "/api/v1/finance/costs?"+q, nil, http.StatusOK)["items"].([]any)
		if len(items) != len(ids) {
			t.Fatalf("%s: %d voci, attese %d", q, len(items), len(ids))
		}
		for i, it := range items {
			if it.(map[string]any)["id"] != ids[i] {
				t.Fatalf("%s: %v", q, it)
			}
		}
	}
	list("view=open_orders", e.order)
	list("view=no_order", loose["id"])
	list("orders="+e.order, inv["id"])
	e.fin.do("GET", "/api/v1/finance/costs?orders=x", nil, http.StatusUnprocessableEntity)
	e.fin.do("PUT", "/api/v1/finance/costs/"+e.order+"/closed", map[string]any{"closed": true}, http.StatusOK)
	e.totals("ordine chiuso", 6_000_000, 0)
	list("view=open_orders")
	if r := e.fin.doRaw("POST", "/api/v1/finance/costs", map[string]any{"order_id": e.order, "source": "invoice", "entry_date": "2026-03-11", "amount_cents": 100}); !strings.Contains(r.body, "order_closed") {
		t.Fatalf("fattura su un ordine chiuso: %d %s", r.status, r.body)
	}
	e.fin.do("PUT", "/api/v1/finance/costs/"+inv["id"].(string), map[string]any{"order_id": e.order, "entry_date": "2026-03-10", "source_ref": "1/bis", "amount_cents": 5_000_000}, http.StatusOK)
	e.fin.do("PUT", "/api/v1/finance/costs/"+e.order+"/closed", map[string]any{"closed": false}, http.StatusOK)
	e.totals("ordine riaperto", 6_000_000, 15_000_000)
	other, _ := e.request("Altro lavoro")
	if r := e.fin.doRaw("PUT", "/api/v1/finance/costs/"+e.order, map[string]any{"element": other, "cost_category_id": e.categories()["CONS"], "entry_date": "2026-03-10", "amount_cents": 20_000_000}); !strings.Contains(r.body, "order_has_invoices") {
		t.Fatalf("ordine con fatture spostato: %d %s", r.status, r.body)
	}
}

// Le fatture importate da un file scalano l'ordine che nominano, e l'annullo dell'importazione lo rimette com'era.
func TestImportedInvoicesDrawTheirOrder(t *testing.T) {
	e := newOrderEnv(t, "ordf")
	profile := e.fin.do("POST", "/api/v1/finance/import-profiles", map[string]any{"name": "Fatture", "mapping": map[string]any{"decimal": ",", "date_format": "GG/MM/AAAA",
		"columns": map[string]string{"Data": "entry_date", "Importo": "amount", "Numero": "source_ref", "N. ordine": "order", "Lavoro": "element", "Voce": "category"}}}, http.StatusCreated)["id"]
	csv := fmt.Sprintf("Data;Importo;Numero;N. ordine;Lavoro;Voce\n15/03/2026;50.000,00;F-1;PO-7;;\n16/03/2026;30.000,00;F-2;;%s;CONS\n17/03/2026;10,00;F-3;PO-99;;\n", e.key)
	run := e.fin.do("POST", "/api/v1/finance/imports", map[string]any{"profile_id": profile, "file_name": "f.csv", "csv": csv}, http.StatusCreated)
	if errs := run["errors"].([]any); len(errs) == 0 || !strings.Contains(errs[0].(map[string]any)["message"].(string), "PO-99") {
		t.Fatalf("l'ordine che non c'è va detto: %v", run["errors"])
	}
	url := "/api/v1/finance/imports/" + run["id"].(string)
	e.fin.do("POST", url+"/confirm", map[string]any{"csv": csv, "skip_errors": true}, http.StatusOK)
	e.totals("dopo l'importazione", 8_000_000, 15_000_000)
	e.fin.do("POST", url+"/rollback", nil, http.StatusOK)
	e.totals("dopo l'annullo", 0, 20_000_000)
}

// Un foglio Excel si legge senza salvare niente; le sue date sono numeri di giorni e le righe vuote non contano.
func TestCostsFromExcel(t *testing.T) {
	e := newOrderEnv(t, "ordx")
	got := uploadSheets(t, e.fin, "/api/v1/finance/imports/sheet", nil, [][]byte{costWorkbook(t)}, http.StatusOK)
	if s := fmt.Sprint(got["rows"]); s != "[[Data Importo] [46097 1200.5]]" {
		t.Fatalf("righe del foglio: %s", s)
	}
	uploadSheets(t, e.fin, "/api/v1/finance/imports/sheet", nil, [][]byte{[]byte("non è un foglio")}, http.StatusUnprocessableEntity)
	csv := fmt.Sprintf("entry_date;amount;element\n46097;1200.50;%s\n;;\n", e.key)
	mapping := map[string]any{"columns": map[string]string{"entry_date": "entry_date", "amount": "amount", "element": "element"}, "delimiter": ";", "decimal": ".",
		"date_format": "GG/MM/AAAA", "defaults": map[string]string{"category": "CONS"}}
	run := e.fin.do("POST", "/api/v1/finance/imports", map[string]any{"mapping": mapping, "file_name": "f.xlsx", "csv": csv}, http.StatusCreated)
	if i64(run["rows_ok"]) != 1 || i64(run["rows_error"]) != 0 || run["preview"].([]any)[0].(map[string]any)["entry_date"] != "2026-03-16" {
		t.Fatalf("prova: %v", run)
	}
}

func costWorkbook(t *testing.T) []byte {
	t.Helper()
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range map[string]string{
		"xl/workbook.xml":            `<workbook ` + ns + `><sheets><sheet name="Costi" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml": `<worksheet ` + ns + `><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Data</t></is></c><c r="B1" t="inlineStr"><is><t>Importo</t></is></c></row>
			<row r="2"><c r="A2"><v>46097</v></c><c r="B2"><v>1200.5</v></c></row></sheetData></worksheet>`,
	} {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write([]byte(body))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// sameFreeInAreas controlla che il libero delle aree sia quello del quadro anche con lavori senza area: una spesa senza
// budget, un budget approvato senza area e uno in approvazione.
func (e *orderEnv) sameFreeInAreas(loose string) {
	e.t.Helper()
	b := e.newBudget(loose, e.categories()["CONS"], 2_000_000, nil)
	if _, err := e.d.Owner.Exec(context.Background(), `update budgets set status = 'submitted' where id = $1`, b["id"]); err != nil {
		e.t.Fatal(err)
	}
	period := e.periods(e.fy)[0]["id"].(string)
	free := i64(e.fin.do("GET", "/api/v1/finance/works?fiscal_year="+e.fy, nil, http.StatusOK)["free_cents"])
	for label, n := range e.tree(e.fin, period) {
		if n["kind"] != "root" {
			continue
		}
		if got := i64(n["residual_cents"]) - i64(n["pending_cents"]); got != free || free != 100_000_000-35_000_000 { // i 10.000 € già spesi stanno dentro i 20.000 chiesti
			e.t.Fatalf("libero nelle aree %d, nel quadro %d (%s: %v)", got, free, label, n)
		}
	}
}

// Il quadro dell'esercizio: una riga per lavoro (richiesta e progetto insieme), chi è oltre il budget davanti, e ciò che
// resta libero al netto di speso, ordinato, approvato da spendere e in approvazione.
func TestYearMoneyByWork(t *testing.T) {
	e := newOrderEnv(t, "ordw")
	var reqID string
	if err := e.d.Owner.QueryRow(context.Background(), `select id from elements where tenant_id = $1 and ref = $2`, e.tenantID, e.key).Scan(&reqID); err != nil {
		t.Fatal(err)
	}
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto app", "template": "mixed"}, http.StatusCreated)
	if _, err := e.d.Owner.Exec(context.Background(), `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, e.tenantID, p["id"], reqID); err != nil {
		t.Fatal(err)
	}
	e.cost(map[string]any{"element": p["key"], "amount_cents": 3_000_000}, http.StatusCreated)
	loose, _ := e.request("Ricerca di mercato")
	e.cost(map[string]any{"element": loose, "amount_cents": 1_000_000}, http.StatusCreated)
	y := e.fin.do("GET", "/api/v1/finance/works?fiscal_year="+e.fy, nil, http.StatusOK)
	works := y["works"].([]any)
	if len(works) != 2 {
		t.Fatalf("lavori: %v", works)
	}
	first, second := works[0].(map[string]any), works[1].(map[string]any)
	if first["element_key"] != loose || i64(first["left_cents"]) != -1_000_000 {
		t.Fatalf("davanti la spesa senza budget: %v", first)
	}
	if second["element_key"] != p["key"] || second["budget_key"] != e.key || i64(second["approved_cents"]) != 33_000_000 || i64(second["spent_cents"]) != 3_000_000 ||
		i64(second["ordered_cents"]) != 20_000_000 || i64(second["left_cents"]) != 10_000_000 {
		t.Fatalf("richiesta e progetto su una riga: %v", second)
	}
	if i64(y["to_spend_cents"]) != 10_000_000 || i64(y["free_cents"]) != i64(y["envelope_cents"])-34_000_000 {
		t.Fatalf("il quadro: %v", y)
	}
	e.sameFreeInAreas(loose)
	empty, _ := e.request("Senza soldi")
	one := e.fin.do("GET", "/api/v1/finance/works?fiscal_year="+e.fy+"&element="+empty, nil, http.StatusOK)["works"].([]any)
	if len(one) != 1 || one[0].(map[string]any)["element_key"] != empty || i64(one[0].(map[string]any)["approved_cents"]) != 0 {
		t.Fatalf("un lavoro ancora senza soldi: %v", one)
	}
	e.team.do("GET", "/api/v1/finance/works", nil, http.StatusForbidden)
}

// La chiusura dell'ordine cambia il residuo come una modifica di importo, anche quando si riapre.
func TestOrderStateFrozenInClosedPeriod(t *testing.T) {
	e := newOrderEnv(t, "ordf")
	closed := e.cost(map[string]any{"source": "purchase_order", "source_ref": "PO-8", "amount_cents": 10_000_000}, http.StatusCreated)["id"].(string)
	set := func(order string, closeOrder bool, want int) map[string]any {
		t.Helper()
		return e.fin.do("PUT", "/api/v1/finance/costs/"+order+"/closed", map[string]any{"closed": closeOrder}, want)
	}
	set(closed, true, http.StatusOK)
	p := e.periods(e.fy)[0]["id"].(string)
	e.fin.do("POST", "/api/v1/budget/periods/"+p+"/close", map[string]any{}, http.StatusOK)
	e.totals("periodo chiuso", 0, 20_000_000)
	for id, closeOrder := range map[string]bool{e.order: true, closed: false} {
		if got := set(id, closeOrder, http.StatusUnprocessableEntity); got["code"] != "validation.finance.cost_period_closed" {
			t.Fatalf("il periodo chiuso deve bloccare la modifica: %v", got)
		}
		e.totals("residuo invariato", 0, 20_000_000)
	}
}

// Anche se la nota di credito azzera il fatturato, i due documenti appartengono ancora allo stesso lavoro.
func TestOrderWithOffsettingInvoicesCannotMove(t *testing.T) {
	e := newOrderEnv(t, "ordo")
	e.cost(map[string]any{"order_id": e.order, "source_ref": "F1", "amount_cents": 1_000_000}, http.StatusCreated)
	e.cost(map[string]any{"order_id": e.order, "source_ref": "N1", "amount_cents": -1_000_000}, http.StatusCreated)
	other, _ := e.request("Secondo lavoro")
	body := map[string]any{"element": other, "cost_category_id": e.categories()["CONS"], "entry_date": "2026-03-10", "amount_cents": 20_000_000}
	if r := e.fin.do("PUT", "/api/v1/finance/costs/"+e.order, body, http.StatusUnprocessableEntity); r["code"] != "validation.finance.order_has_invoices" {
		t.Fatalf("l'ordine ha ancora due documenti: %v", r)
	}
	e.totals("ordine ancora sul primo lavoro", 0, 20_000_000)
}
