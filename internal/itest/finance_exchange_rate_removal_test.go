//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Un cambio sbagliato si toglie finché nessun costo lo usa; quello usato resta e il rifiuto dice perché. Un cambio
// più recente copre i costi successivi: quello di prima, senza costi suoi, si toglie.
func TestExchangeRateRemovalKeepsRatesInUse(t *testing.T) {
	f := newFinanceRegressionEnv(t)
	const rates = "/api/v1/finance/exchange-rates"
	for day, rate := range map[string]float64{"2026-01-01": 0.9, "2026-02-01": 0.92, "2026-06-01": 0.95} {
		f.a.fin.do("PUT", rates, map[string]any{"currency": "USD", "valid_on": day, "rate_to_base": rate}, http.StatusOK)
	}
	cost := f.costBody(f.requestKey()) // al 1° marzo: lo converte il cambio di febbraio
	cost["currency"] = "USD"
	id := f.a.fin.do("POST", "/api/v1/finance/costs", cost, http.StatusCreated)["id"].(string)

	if r := f.a.fin.do("DELETE", rates+"/USD/2026-02-01", nil, http.StatusUnprocessableEntity); r["code"] != "validation.finance.exchange_rate_in_use" {
		t.Fatalf("rifiuto senza motivo: %v", r)
	}
	f.a.fin.do("DELETE", rates+"/USD/2026-01-01", nil, http.StatusNoContent)
	f.a.fin.do("DELETE", rates+"/USD/2026-06-01", nil, http.StatusNoContent)
	f.a.fin.do("DELETE", rates+"/USD/2026-06-01", nil, http.StatusNotFound)

	f.a.fin.do("DELETE", "/api/v1/finance/costs/"+id, nil, http.StatusNoContent)
	f.a.fin.do("DELETE", rates+"/USD/2026-02-01", nil, http.StatusNoContent)
	if n := len(f.a.fin.do("GET", rates, nil, http.StatusOK)["items"].([]any)); n != 0 {
		t.Fatalf("cambi rimasti: %d", n)
	}
}
