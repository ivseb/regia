//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Struttura: organigramma, anagrafiche della finanza (esercizi, categorie, fonti, cambi, impostazioni) e earned value.

// financeRegressionNoOrgWrite: la struttura la modificano l'amministratore e la finanza, non chi gestisce un'unità.
func financeRegressionNoOrgWrite() []financeRegressionDenial {
	return []financeRegressionDenial{{who: "area"}, {who: "dev"}, {who: "team"}, {who: "sponsor"}, {who: "auditor"}}
}

func (f *financeRegressionEnv) unitNames() map[string]string {
	f.t.Helper()
	out := map[string]string{}
	for _, u := range f.a.fin.do("GET", "/api/v1/org/units?archived=1", nil, http.StatusOK)["items"].([]any) {
		m := u.(map[string]any)
		out[m["id"].(string)] = m["name"].(string) + "|" + fmt.Sprint(m["parent_id"])
	}
	return out
}

func (f *financeRegressionEnv) unitMembers(unit string) []any {
	f.t.Helper()
	return f.a.fin.do("GET", "/api/v1/org/units/"+unit+"/members", nil, http.StatusOK)["items"].([]any)
}

// orgCSV propone una sola unità nuova, con codice e nome distinti a ogni chiamata.
func (f *financeRegressionEnv) orgCSV() string {
	f.seq++
	return fmt.Sprintf("codice;nome;padre;tipo\nIT-N%d;Unità importata %d;IT;reparto\n", f.seq, f.seq)
}

func (f *financeRegressionEnv) projectEV(key string) map[string]any {
	f.t.Helper()
	return f.a.fin.do("GET", "/api/v1/demand/requests/"+key+"/ev", nil, http.StatusOK)
}

var financeRegressionStructureCases = []financeRegressionCase{
	{route: "POST /api/v1/org/units", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		name := f.name("Unità nuova")
		body := map[string]any{"name": name, "kind": "department", "parent_id": f.a.it}
		return financeRegressionCall{method: "POST", path: "/api/v1/org/units", body: body, status: http.StatusCreated, denied: financeRegressionNoOrgWrite(),
			foreign: http.StatusUnprocessableEntity, // il padre della prima organizzazione «non esiste» per l'altra
			verify: func() {
				for _, v := range f.unitNames() {
					if strings.HasPrefix(v, name+"|") {
						return
					}
				}
				f.t.Fatalf("unità %q non creata", name)
			}}
	}},
	{route: "PATCH /api/v1/org/units/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		name := f.name("Sviluppo rinominato")
		return financeRegressionCall{method: "PATCH", path: "/api/v1/org/units/" + f.a.dsv, body: map[string]any{"name": name}, status: http.StatusOK,
			denied: financeRegressionNoOrgWrite(),
			verify: func() {
				if got := f.unitNames()[f.a.dsv]; !strings.HasPrefix(got, name+"|") {
					f.t.Fatalf("unità dopo la modifica: %s", got)
				}
			}}
	}},
	{route: "POST /api/v1/org/units/{id}/move", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		return financeRegressionCall{method: "POST", path: "/api/v1/org/units/" + f.a.dinf + "/move", body: map[string]any{"parent_id": f.a.marketing},
			status: http.StatusOK, denied: financeRegressionNoOrgWrite(), foreign: http.StatusUnprocessableEntity, // «unità inesistente»: risponde la validazione
			verify: func() {
				if got := f.unitNames()[f.a.dinf]; !strings.HasSuffix(got, "|"+f.a.marketing) {
					f.t.Fatalf("unità dopo lo spostamento: %s", got)
				}
			}}
	}},
	{route: "PUT /api/v1/org/units/{id}/members/{member}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		return financeRegressionCall{method: "PUT", path: "/api/v1/org/units/" + f.a.dsv + "/members/" + f.a.team.member, body: map[string]any{"role": "member"},
			status: http.StatusOK, denied: financeRegressionNoOrgWrite(), foreign: http.StatusUnprocessableEntity,
			verify: func() {
				for _, m := range f.unitMembers(f.a.dsv) {
					if m.(map[string]any)["member_id"] == f.a.team.member {
						return
					}
				}
				f.t.Fatalf("la persona non è nell'unità: %v", f.unitMembers(f.a.dsv))
			}}
	}},
	{route: "DELETE /api/v1/org/units/{id}/members/{member}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		f.a.fin.do("PUT", "/api/v1/org/units/"+f.a.dinf+"/members/"+f.a.pm.member, map[string]any{"role": "member"}, http.StatusOK)
		return financeRegressionCall{method: "DELETE", path: "/api/v1/org/units/" + f.a.dinf + "/members/" + f.a.pm.member, status: http.StatusNoContent,
			denied: financeRegressionNoOrgWrite(),
			verify: func() {
				for _, m := range f.unitMembers(f.a.dinf) {
					if m.(map[string]any)["member_id"] == f.a.pm.member {
						f.t.Fatal("la persona è ancora nell'unità")
					}
				}
			}}
	}},
	{route: "POST /api/v1/org/import/preview", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		// L'anteprima non scrive e il file cita codici, non identificativi: l'altra organizzazione lo legge sul proprio organigramma.
		return financeRegressionCall{method: "POST", path: "/api/v1/org/import/preview", body: map[string]any{"csv": f.orgCSV()}, status: http.StatusOK,
			readOnly: true, denied: financeRegressionNoOrgWrite(), foreign: http.StatusOK}
	}},
	{route: "POST /api/v1/org/import/confirm", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		csv := f.orgCSV()
		pre := f.a.fin.do("POST", "/api/v1/org/import/preview", map[string]any{"csv": csv}, http.StatusOK)
		before := len(f.unitNames())
		return financeRegressionCall{method: "POST", path: "/api/v1/org/import/confirm", body: map[string]any{"csv": csv, "sha256": pre["sha256"]},
			status: http.StatusOK, denied: financeRegressionNoOrgWrite(), foreign: http.StatusOK, // il file cita codici: scrive solo nell'organigramma di chi lo carica
			verify: func() {
				if n := len(f.unitNames()); n != before+1 {
					f.t.Fatalf("unità dopo l'importazione: %d, prima %d", n, before)
				}
			}}
	}},
	{route: "PUT /api/v1/finance/settings", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		return financeRegressionCall{method: "PUT", path: "/api/v1/finance/settings", body: map[string]any{"alert_thresholds": []int{60, 85}}, status: http.StatusOK,
			denied: financeRegressionNoWrite(), foreign: http.StatusOK, // le impostazioni sono dell'organizzazione di chi scrive
			verify: func() {
				th := f.a.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["settings"].(map[string]any)["alert_thresholds"].([]any)
				if len(th) != 2 || i64(th[0]) != 60 || i64(th[1]) != 85 {
					f.t.Fatalf("soglie di avviso: %v", th)
				}
			}}
	}},
	{route: "POST /api/v1/finance/fiscal-years", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		f.seq++
		y := 2060 + f.seq
		body := map[string]any{"name": fmt.Sprint(y), "start_date": fmt.Sprintf("%d-01-01", y), "end_date": fmt.Sprintf("%d-12-31", y), "envelope_cents": 5_000_000}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/fiscal-years", body: body, status: http.StatusCreated, denied: financeRegressionNoWrite(),
			foreign: http.StatusCreated, // non cita nulla della prima organizzazione
			verify: func() {
				for _, fy := range f.a.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["fiscal_years"].([]any) {
					if fy.(map[string]any)["name"] == fmt.Sprint(y) {
						return
					}
				}
				f.t.Fatalf("esercizio %d non creato", y)
			}}
	}},
	{route: "PATCH /api/v1/finance/fiscal-years/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		name := f.name("Esercizio")
		return financeRegressionCall{method: "PATCH", path: "/api/v1/finance/fiscal-years/" + f.a.fy, body: map[string]any{"name": name}, status: http.StatusOK,
			denied: financeRegressionNoWrite(),
			verify: func() {
				for _, fy := range f.a.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["fiscal_years"].([]any) {
					if m := fy.(map[string]any); m["id"] == f.a.fy && m["name"] == name {
						return
					}
				}
				f.t.Fatal("esercizio non rinominato")
			}}
	}},
	{route: "POST /api/v1/finance/categories", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		f.seq++
		code := fmt.Sprintf("RX%d", f.seq)
		body := map[string]any{"name": f.name("Categoria"), "code": code, "nature": "opex"}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/categories", body: body, status: http.StatusCreated, denied: financeRegressionNoWrite(),
			foreign: http.StatusCreated, // non cita nulla della prima organizzazione
			verify: func() {
				if _, ok := f.a.categories()[code]; !ok {
					f.t.Fatalf("categoria %s non creata", code)
				}
			}}
	}},
	{route: "PATCH /api/v1/finance/categories/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		id := f.a.categories()["LIC"]
		name := f.name("Licenze rinominate")
		return financeRegressionCall{method: "PATCH", path: "/api/v1/finance/categories/" + id, body: map[string]any{"name": name}, status: http.StatusOK,
			denied: financeRegressionNoWrite(),
			verify: func() {
				for _, c := range f.a.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
					if m := c.(map[string]any); m["id"] == id && m["name"] == name {
						return
					}
				}
				f.t.Fatal("categoria non rinominata")
			}}
	}},
	{route: "POST /api/v1/finance/funding-sources", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		f.seq++
		body := map[string]any{"name": f.name("Fonte"), "code": fmt.Sprintf("FS%d", f.seq)}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/funding-sources", body: body, status: http.StatusCreated, denied: financeRegressionNoWrite(),
			foreign: http.StatusCreated, // non cita nulla della prima organizzazione
			verify: func() {
				if n := len(f.a.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["funding_sources"].([]any)); n < 1 {
					f.t.Fatal("fonte non creata")
				}
			}}
	}},
	{route: "PATCH /api/v1/finance/funding-sources/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		f.seq++
		id := f.a.fin.do("POST", "/api/v1/finance/funding-sources", map[string]any{"name": f.name("Fonte"), "code": fmt.Sprintf("FP%d", f.seq)}, http.StatusCreated)["id"].(string)
		return financeRegressionCall{method: "PATCH", path: "/api/v1/finance/funding-sources/" + id, body: map[string]any{"active": false}, status: http.StatusOK,
			denied: financeRegressionNoWrite(),
			verify: func() {
				for _, s := range f.a.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["funding_sources"].([]any) {
					if m := s.(map[string]any); m["id"] == id && m["active"] == false {
						return
					}
				}
				f.t.Fatal("fonte non disattivata")
			}}
	}},
	{route: "PUT /api/v1/finance/exchange-rates", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		body := map[string]any{"currency": "USD", "valid_on": "2026-01-01", "rate_to_base": 0.9}
		return financeRegressionCall{method: "PUT", path: "/api/v1/finance/exchange-rates", body: body, status: http.StatusOK, denied: financeRegressionNoWrite(),
			foreign: http.StatusOK, // i cambi sono dell'organizzazione di chi scrive
			verify: func() {
				if n := len(f.a.fin.do("GET", "/api/v1/finance/exchange-rates", nil, http.StatusOK)["items"].([]any)); n < 1 {
					f.t.Fatal("cambio non registrato")
				}
			}}
	}},
	{route: "PUT /api/v1/demand/requests/{ref}/ev", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		key := f.requestKey()
		body := map[string]any{"ev_enabled": true, "ev_method": "percent_complete", "percent_complete": 40}
		return financeRegressionCall{method: "PUT", path: "/api/v1/demand/requests/" + key + "/ev", body: body, status: http.StatusOK,
			denied: []financeRegressionDenial{{who: "dev"}, {who: "team"}, {who: "auditor"}},
			verify: func() {
				if p := f.projectEV(key); p["ev_enabled"] != true {
					f.t.Fatalf("earned value non attivato: %v", p)
				}
			}}
	}},
	{route: "POST /api/v1/demand/requests/{ref}/ev/snapshots", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		key := f.requestKey()
		f.a.fin.do("PUT", "/api/v1/demand/requests/"+key+"/ev", map[string]any{"ev_enabled": true, "ev_method": "percent_complete", "percent_complete": 40}, http.StatusOK)
		before := len(f.projectEV(key)["snapshots"].([]any))
		return financeRegressionCall{method: "POST", path: "/api/v1/demand/requests/" + key + "/ev/snapshots", body: map[string]any{"as_of": "2026-03-31"},
			status: http.StatusOK, denied: []financeRegressionDenial{{who: "dev"}, {who: "team"}, {who: "auditor"}},
			verify: func() {
				if n := len(f.projectEV(key)["snapshots"].([]any)); n != before+1 {
					f.t.Fatalf("fotografie: %d, prima %d", n, before)
				}
			}}
	}},
}

func TestRegressionFinanceStructureAllowed(t *testing.T) {
	financeRegressionAllowed(t, financeRegressionStructureCases)
}
func TestRegressionFinanceStructureDenied(t *testing.T) {
	financeRegressionDenied(t, financeRegressionStructureCases)
}
func TestRegressionFinanceStructureIsolated(t *testing.T) {
	financeRegressionIsolated(t, financeRegressionStructureCases)
}
