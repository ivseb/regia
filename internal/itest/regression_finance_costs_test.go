//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Costi, ore, tariffe e importazioni: i dati riservati della finanza (finance.read per leggerli, finance.write per
// scriverli).

// requestKey crea una richiesta nuova e ne restituisce la chiave.
func (f *financeRegressionEnv) requestKey() string {
	f.t.Helper()
	f.base()
	key, _ := f.a.request(f.name("Richiesta dei costi"))
	return key
}

// costBody è una voce di costo valida su una richiesta.
func (f *financeRegressionEnv) costBody(key string) map[string]any {
	return map[string]any{"element": key, "cost_category_id": f.a.categories()["LIC"], "entry_date": "2026-03-01", "amount_cents": 123_400,
		"source": "invoice", "description": "Licenze"}
}

func (f *financeRegressionEnv) costCount(key string) int {
	f.t.Helper()
	return int(i64(f.a.fin.do("GET", "/api/v1/finance/costs?element="+key, nil, http.StatusOK)["count"]))
}

func (f *financeRegressionEnv) workLogCount(key string) int {
	f.t.Helper()
	return len(f.a.fin.do("GET", "/api/v1/finance/work-logs?element="+key, nil, http.StatusOK)["items"].([]any))
}

// roleKey dà una chiave di ruolo nuova: le tariffe dello stesso ruolo non si sovrappongono.
func (f *financeRegressionEnv) roleKey() string {
	return strings.ToLower(strings.ReplaceAll(f.name("ruolo"), " ", "-"))
}

func (f *financeRegressionEnv) rateCount() int {
	f.t.Helper()
	return len(f.a.fin.do("GET", "/api/v1/finance/rates", nil, http.StatusOK)["items"].([]any))
}

func (f *financeRegressionEnv) newRate() string {
	f.t.Helper()
	f.base()
	return f.a.fin.do("POST", "/api/v1/finance/rates", map[string]any{"role_key": f.roleKey(), "hourly_cents": 5000, "valid_from": "2026-01-01"},
		http.StatusCreated)["id"].(string)
}

// importMapping è la mappatura dei costi con le colonne di un CSV di prova.
func financeRegressionImportMapping() map[string]any {
	return map[string]any{"columns": map[string]string{"Data": "entry_date", "Elemento": "element", "Importo": "amount",
		"Categoria": "category", "Fornitore": "supplier", "Numero": "source_ref"}, "date_format": "GG/MM/AAAA", "decimal": ","}
}

func (f *financeRegressionEnv) newProfile() string {
	f.t.Helper()
	f.base()
	return f.a.fin.do("POST", "/api/v1/finance/import-profiles", map[string]any{"name": f.name("Fatture"), "mapping": financeRegressionImportMapping()},
		http.StatusCreated)["id"].(string)
}

// importCSV ha due righe valide con numeri di fattura nuovi (l'importazione scarta i duplicati).
func (f *financeRegressionEnv) importCSV(key string) string {
	f.seq++
	return fmt.Sprintf("Data;Elemento;Importo;Categoria;Fornitore;Numero\n15/03/2026;%s;1.234,56;CONS;Studio Alfa;F-%d-1\n16/03/2026;%s;500,00;LIC;Beta srl;F-%d-2\n",
		key, f.seq, key, f.seq)
}

// importPreview prepara la prova di un'importazione e restituisce l'identificativo, il file e la richiesta.
func (f *financeRegressionEnv) importPreview() (run, csv, key string) {
	f.t.Helper()
	key = f.requestKey()
	csv = f.importCSV(key)
	run = f.a.fin.do("POST", "/api/v1/finance/imports", map[string]any{"profile_id": f.newProfile(), "file_name": "fatture.csv", "csv": csv},
		http.StatusCreated)["id"].(string)
	return run, csv, key
}

var financeRegressionCostCases = []financeRegressionCase{
	{route: "POST /api/v1/finance/costs", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		key := f.requestKey()
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/costs", body: f.costBody(key), status: http.StatusCreated,
			denied: financeRegressionNoWrite(),
			verify: func() {
				if n := f.costCount(key); n != 1 {
					f.t.Fatalf("voci di costo: %d", n)
				}
			}}
	}},
	{route: "DELETE /api/v1/finance/costs/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		key := f.requestKey()
		id := f.a.fin.do("POST", "/api/v1/finance/costs", f.costBody(key), http.StatusCreated)["id"].(string)
		return financeRegressionCall{method: "DELETE", path: "/api/v1/finance/costs/" + id, status: http.StatusNoContent, denied: financeRegressionNoWrite(),
			verify: func() {
				if n := f.costCount(key); n != 0 {
					f.t.Fatalf("voci dopo la cancellazione: %d", n)
				}
			}}
	}},
	{route: "POST /api/v1/finance/work-logs", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		key := f.requestKey()
		body := map[string]any{"element": key, "member_id": f.a.team.member, "work_date": "2026-03-10", "hours": 8, "role_key": "backend"}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/work-logs", body: body, status: http.StatusCreated, denied: financeRegressionNoWrite(),
			verify: func() {
				if n := f.workLogCount(key); n != 1 {
					f.t.Fatalf("ore registrate: %d", n)
				}
			}}
	}},
	{route: "DELETE /api/v1/finance/work-logs/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		key := f.requestKey()
		id := f.a.fin.do("POST", "/api/v1/finance/work-logs", map[string]any{"element": key, "member_id": f.a.team.member, "work_date": "2026-03-10",
			"hours": 8, "role_key": "backend"}, http.StatusCreated)["id"].(string)
		return financeRegressionCall{method: "DELETE", path: "/api/v1/finance/work-logs/" + id, status: http.StatusNoContent, denied: financeRegressionNoWrite(),
			verify: func() {
				if n := f.workLogCount(key); n != 0 {
					f.t.Fatalf("ore dopo la cancellazione: %d", n)
				}
			}}
	}},
	{route: "POST /api/v1/finance/work-logs/recompute", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		// Il ricalcolo non cita nulla: per l'altra organizzazione vale la sua e la prima non cambia.
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/work-logs/recompute", status: http.StatusOK, denied: financeRegressionNoWrite(),
			foreign: http.StatusOK}
	}},
	{route: "POST /api/v1/finance/rates", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		before := f.rateCount()
		body := map[string]any{"role_key": f.roleKey(), "hourly_cents": 5000, "valid_from": "2026-01-01"}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/rates", body: body, status: http.StatusCreated, denied: financeRegressionNoWrite(),
			foreign: http.StatusCreated, // non cita nulla della prima organizzazione
			verify: func() {
				if n := f.rateCount(); n != before+1 {
					f.t.Fatalf("tariffe: %d, prima %d", n, before)
				}
			}}
	}},
	{route: "PATCH /api/v1/finance/rates/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		id := f.newRate()
		body := map[string]any{"role_key": f.roleKey(), "hourly_cents": 6500, "valid_from": "2026-01-01"}
		return financeRegressionCall{method: "PATCH", path: "/api/v1/finance/rates/" + id, body: body, status: http.StatusOK, denied: financeRegressionNoWrite(),
			verify: func() {
				for _, r := range f.a.fin.do("GET", "/api/v1/finance/rates", nil, http.StatusOK)["items"].([]any) {
					if m := r.(map[string]any); m["id"] == id && i64(m["hourly_cents"]) == 6500 {
						return
					}
				}
				f.t.Fatal("tariffa non aggiornata")
			}}
	}},
	{route: "DELETE /api/v1/finance/rates/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		id := f.newRate()
		before := f.rateCount()
		return financeRegressionCall{method: "DELETE", path: "/api/v1/finance/rates/" + id, status: http.StatusNoContent, denied: financeRegressionNoWrite(),
			verify: func() {
				if n := f.rateCount(); n != before-1 {
					f.t.Fatalf("tariffe dopo la cancellazione: %d, prima %d", n, before)
				}
			}}
	}},
	{route: "POST /api/v1/finance/import-profiles", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		body := map[string]any{"name": f.name("Profilo"), "mapping": financeRegressionImportMapping()}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/import-profiles", body: body, status: http.StatusCreated, denied: financeRegressionNoWrite(),
			foreign: http.StatusCreated, // non cita nulla della prima organizzazione
			verify: func() {
				if n := len(f.a.fin.do("GET", "/api/v1/finance/import-profiles", nil, http.StatusOK)["items"].([]any)); n < 1 {
					f.t.Fatal("profilo non creato")
				}
			}}
	}},
	{route: "PUT /api/v1/finance/import-profiles/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		id := f.newProfile()
		body := map[string]any{"name": "Profilo rinominato", "mapping": financeRegressionImportMapping()}
		return financeRegressionCall{method: "PUT", path: "/api/v1/finance/import-profiles/" + id, body: body, status: http.StatusOK, denied: financeRegressionNoWrite(),
			foreign: http.StatusUnprocessableEntity, // «profilo inesistente»: risponde la validazione
			verify: func() {
				for _, p := range f.a.fin.do("GET", "/api/v1/finance/import-profiles", nil, http.StatusOK)["items"].([]any) {
					if m := p.(map[string]any); m["id"] == id && m["name"] == "Profilo rinominato" {
						return
					}
				}
				f.t.Fatal("profilo non rinominato")
			}}
	}},
	{route: "DELETE /api/v1/finance/import-profiles/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		id := f.newProfile()
		return financeRegressionCall{method: "DELETE", path: "/api/v1/finance/import-profiles/" + id, status: http.StatusNoContent, denied: financeRegressionNoWrite(),
			verify: func() {
				for _, p := range f.a.fin.do("GET", "/api/v1/finance/import-profiles", nil, http.StatusOK)["items"].([]any) {
					if p.(map[string]any)["id"] == id {
						f.t.Fatal("profilo ancora presente")
					}
				}
			}}
	}},
	{route: "POST /api/v1/finance/imports", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		key := f.requestKey()
		body := map[string]any{"profile_id": f.newProfile(), "file_name": "fatture.csv", "csv": f.importCSV(key)}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/imports", body: body, status: http.StatusCreated, denied: financeRegressionNoWrite(),
			foreign: http.StatusUnprocessableEntity, // il profilo della prima organizzazione «non esiste» per l'altra
			verify: func() {
				// La prova registra l'esecuzione ma non scrive nessuna voce di costo.
				if n := f.costCount(key); n != 0 {
					f.t.Fatalf("la prova ha scritto %d voci", n)
				}
			}}
	}},
	{route: "POST /api/v1/finance/imports/{id}/confirm", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		run, csv, key := f.importPreview()
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/imports/" + run + "/confirm", body: map[string]any{"csv": csv}, status: http.StatusOK,
			denied: financeRegressionNoWrite(),
			verify: func() {
				if n := f.costCount(key); n != 2 {
					f.t.Fatalf("voci importate: %d", n)
				}
			}}
	}},
	{route: "POST /api/v1/finance/imports/{id}/rollback", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		run, csv, key := f.importPreview()
		f.a.fin.do("POST", "/api/v1/finance/imports/"+run+"/confirm", map[string]any{"csv": csv}, http.StatusOK)
		if f.costCount(key) != 2 {
			f.t.Fatal("l'importazione doveva scrivere due voci")
		}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/imports/" + run + "/rollback", status: http.StatusOK, denied: financeRegressionNoWrite(),
			verify: func() {
				if n := f.costCount(key); n != 0 {
					f.t.Fatalf("voci dopo l'annullamento: %d", n)
				}
			}}
	}},
}

func TestRegressionFinanceCostsAllowed(t *testing.T) {
	financeRegressionAllowed(t, financeRegressionCostCases)
}
func TestRegressionFinanceCostsDenied(t *testing.T) {
	financeRegressionDenied(t, financeRegressionCostCases)
}
func TestRegressionFinanceCostsIsolated(t *testing.T) {
	financeRegressionIsolated(t, financeRegressionCostCases)
}
