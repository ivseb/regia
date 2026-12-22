//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"
)

// Impostazioni del budget, periodi e chiusure: aprire, chiudere e riaprire un periodo muove gli importi dei nodi.

// year crea un esercizio nuovo e distinto da quelli già creati (nel futuro, quindi con i periodi in pianificazione) e
// restituisce l'esercizio e il suo primo periodo.
func (f *financeRegressionEnv) year() (fy string, period map[string]any) {
	f.t.Helper()
	f.seq++
	y := 2040 + f.seq
	fy = f.a.fiscalYear(fmt.Sprint(y), fmt.Sprintf("%d-01-01", y), fmt.Sprintf("%d-12-31", y), 90_000_000)
	return fy, f.a.periods(fy)[0]
}

// periodStatus rilegge lo stato di un periodo come la finanza.
func (f *financeRegressionEnv) periodStatus(fy, id string) string {
	f.t.Helper()
	for _, p := range f.a.periods(fy) {
		if p["id"] == id {
			return p["status"].(string)
		}
	}
	f.t.Fatalf("periodo %s non trovato", id)
	return ""
}

func (f *financeRegressionEnv) openYear() (fy string, period map[string]any) {
	f.t.Helper()
	fy, period = f.year()
	f.a.fin.do("POST", "/api/v1/budget/periods/"+period["id"].(string)+"/open", nil, http.StatusOK)
	return fy, period
}

// financeRegressionNoPeriodWrite: nemmeno il responsabile dell'area (che ripartisce) apre o chiude i periodi.
func financeRegressionNoPeriodWrite() []financeRegressionDenial {
	return []financeRegressionDenial{{who: "area"}, {who: "team"}, {who: "sponsor"}, {who: "auditor"}}
}

var financeRegressionClosingCases = []financeRegressionCase{
	{route: "PUT /api/v1/budget/settings", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		return financeRegressionCall{method: "PUT", path: "/api/v1/budget/settings", body: map[string]any{"warn_days": 45}, status: http.StatusOK,
			foreign: http.StatusOK, // le impostazioni sono dell'organizzazione di chi scrive: non citano nulla dell'altra
			denied:  financeRegressionNoPeriodWrite(),
			verify: func() {
				if got := i64(f.a.fin.do("GET", "/api/v1/budget/settings", nil, http.StatusOK)["warn_days"]); got != 45 {
					f.t.Fatalf("giorni di preavviso: %d", got)
				}
			}}
	}},
	{route: "POST /api/v1/budget/fiscal-years/{id}/periods", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		// Senza plafond l'esercizio non ha ancora stanziamenti: la suddivisione in periodi si può cambiare.
		f.seq++
		y := 2040 + f.seq
		fy := f.a.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": fmt.Sprint(y), "start_date": fmt.Sprintf("%d-01-01", y),
			"end_date": fmt.Sprintf("%d-12-31", y)}, http.StatusCreated)["id"].(string)
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/fiscal-years/" + fy + "/periods", body: map[string]any{"granularity": "quarter"},
			// per l'altra organizzazione l'esercizio «non esiste»: risponde la validazione, non un 404
			status: http.StatusOK, foreign: http.StatusUnprocessableEntity, denied: financeRegressionNoPeriodWrite(),
			verify: func() {
				if n := len(f.a.periods(fy)); n != 4 {
					f.t.Fatalf("periodi trimestrali: %d", n)
				}
			}}
	}},
	{route: "POST /api/v1/budget/periods/{id}/open", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		fy, p := f.year()
		id := p["id"].(string)
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/periods/" + id + "/open", status: http.StatusOK, denied: financeRegressionNoPeriodWrite(),
			verify: func() {
				if got := f.periodStatus(fy, id); got != "open" {
					f.t.Fatalf("stato del periodo: %s", got)
				}
			}}
	}},
	{route: "POST /api/v1/budget/periods/{id}/root", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		fy, p := f.year()
		id := p["id"].(string)
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/periods/" + id + "/root", body: map[string]any{"amount_cents": 80_000_000, "reason": "Plafond rivisto"},
			status: http.StatusOK, denied: financeRegressionNoPeriodWrite(),
			verify: func() {
				if got := f.allocatedIn(id, "Plafond"); got != 80_000_000 {
					f.t.Fatalf("plafond del periodo %s: %d", fy, got)
				}
			}}
	}},
	{route: "POST /api/v1/budget/periods/{id}/start-closing", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		fy, p := f.openYear()
		id := p["id"].(string)
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/periods/" + id + "/start-closing", status: http.StatusOK, denied: financeRegressionNoPeriodWrite(),
			verify: func() {
				if got := f.periodStatus(fy, id); got != "closing" {
					f.t.Fatalf("stato del periodo: %s", got)
				}
			}}
	}},
	{route: "POST /api/v1/budget/periods/{id}/close", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		fy, p := f.openYear()
		id := p["id"].(string)
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/periods/" + id + "/close", body: map[string]any{}, status: http.StatusOK,
			denied: financeRegressionNoPeriodWrite(),
			verify: func() {
				if got := f.periodStatus(fy, id); got != "closed" {
					f.t.Fatalf("stato del periodo: %s", got)
				}
			}}
	}},
	{route: "POST /api/v1/budget/periods/{id}/undo-close", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		fy, p := f.openYear()
		id := p["id"].(string)
		f.a.fin.do("POST", "/api/v1/budget/periods/"+id+"/close", map[string]any{}, http.StatusOK)
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/periods/" + id + "/undo-close", status: http.StatusOK,
			denied: financeRegressionNoPeriodWrite(),
			verify: func() {
				if got := f.periodStatus(fy, id); got != "open" {
					f.t.Fatalf("stato del periodo dopo la riapertura: %s", got)
				}
			}}
	}},
}

// allocatedIn restituisce lo stanziato del primo nodo del periodo la cui etichetta contiene label.
func (f *financeRegressionEnv) allocatedIn(period, label string) int64 {
	f.t.Helper()
	return f.a.allocated(period, label)
}

func TestRegressionFinanceClosingAllowed(t *testing.T) {
	financeRegressionAllowed(t, financeRegressionClosingCases)
}
func TestRegressionFinanceClosingDenied(t *testing.T) {
	financeRegressionDenied(t, financeRegressionClosingCases)
}
func TestRegressionFinanceClosingIsolated(t *testing.T) {
	financeRegressionIsolated(t, financeRegressionClosingCases)
}

// Un periodo chiuso non si riapre senza il permesso e finché è chiuso gli stanziamenti non si toccano: né da chi
// ripartisce, né dalla finanza; niente cambia nel registro.
func TestRegressionFinanceClosedPeriodStaysClosed(t *testing.T) {
	f := newFinanceRegressionEnv(t)
	period, ids := f.base()
	f.a.fin.do("POST", "/api/v1/budget/periods/"+period+"/close", map[string]any{}, http.StatusOK)
	before := f.fingerprint(f.a)
	for _, who := range []string{"area", "dev", "team", "auditor"} {
		if r := f.user(who, false).doRaw("POST", "/api/v1/budget/periods/"+period+"/undo-close", nil); r.status != http.StatusForbidden && r.status != http.StatusNotFound {
			t.Errorf("%s: riapertura del periodo chiuso: %d %s", who, r.status, r.body)
		}
	}
	f.expect("fin", f.a.fin, "PUT", "/api/v1/budget/allocations/"+ids["dev"]+"/amount", map[string]any{"amount_cents": 1_000_000}, http.StatusUnprocessableEntity)
	f.expect("area", f.a.area, "POST", "/api/v1/budget/allocations", map[string]any{"period_id": period, "parent_id": ids["it"], "org_unit_id": f.a.marketing,
		"amount_cents": 1}, http.StatusUnprocessableEntity)
	f.mustSame("periodo chiuso", f.a, before)
}
