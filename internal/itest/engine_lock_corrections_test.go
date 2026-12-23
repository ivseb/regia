//go:build devtools

package itest

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// historyOf restituisce le voci della storia dell'elemento con quel genere e quella chiave.
func historyOf(u *user, id, kind, field string) []map[string]any {
	out := []map[string]any{}
	for _, a := range u.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)["items"].([]any) {
		if m := a.(map[string]any); m["kind"] == kind && m["field_key"] == field {
			out = append(out, m)
		}
	}
	return out
}

// correctionNotes sono gli avvisi di correzione arrivati alla persona.
func correctionNotes(u *user) []string {
	out := []string{}
	for _, n := range u.notes() {
		if n["kind"] == "correction" {
			out = append(out, cStr(cObj(n["payload"])["fields"])+"|"+cStr(cObj(n["payload"])["reason"]))
		}
	}
	return out
}

func cStr(v any) string { s, _ := v.(string); return s }

// twoUnits crea due unità organizzative e restituisce i loro identificatori.
func (e *blocksEnv) twoUnits() (first, second string) {
	e.t.Helper()
	e.tx(func(tx pgx.Tx) error {
		if err := tx.QueryRow(context.Background(), `insert into org_units (tenant_id, name, kind) values (app_tenant(), 'Vendite', 'department') returning id::text`).Scan(&first); err != nil {
			return err
		}
		return tx.QueryRow(context.Background(), `insert into org_units (tenant_id, name, kind) values (app_tenant(), 'Sinistri', 'department') returning id::text`).Scan(&second)
	})
	return first, second
}

// L'unità sbagliata scoperta dopo l'approvazione: chi ha il ruolo la corregge sul posto con il motivo, la
// richiesta non cambia fase, la storia tiene prima e dopo, chi ha approvato e la finanza lo sanno.
func TestLockCorrectionInPlace(t *testing.T) {
	e := newBlocksEnv(t, "correzioni")
	first, second := e.twoUnits()
	key, id := e.request("Portale agenti", 4_000_000)
	path := "/api/v1/demand/requests/" + id
	e.dm.do("PATCH", path, map[string]any{"requesting_unit_id": first}, http.StatusNoContent)
	budgetApprovato(t, id)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	e.approveAll(key)

	// Finché nessuno l'ha scelto, si torna indietro di fase.
	if got := e.dm.do("PATCH", path, map[string]any{"requesting_unit_id": second}, http.StatusUnprocessableEntity); got["code"] != "validation.field_locked" {
		t.Fatalf("unità bloccata senza una scelta: %v", got)
	}
	set := "/api/v1/types/business_request/locks/unit/correction"
	e.cur.do("PUT", set, map[string]any{"roles": []string{"demand_manager"}}, http.StatusForbidden)
	e.admin.do("PUT", set, map[string]any{"roles": []string{"ruolo_che_non_esiste"}}, http.StatusUnprocessableEntity)
	e.admin.do("PUT", "/api/v1/types/business_request/locks/inesistente/correction", map[string]any{"roles": []string{"pmo"}}, http.StatusUnprocessableEntity)
	tl := e.admin.do("PUT", set, map[string]any{"roles": []string{"pmo", "demand_manager"}}, http.StatusOK)
	if r := cList(tl["responsible"]); len(r) != 2 {
		t.Fatalf("ruoli responsabili proposti: %v", r)
	}
	for _, it := range cList(tl["items"]) {
		if m := cObj(it); m["key"] == "unit" && len(cList(m["correct_by"])) != 2 {
			t.Fatalf("scelta salvata: %v", m)
		}
	}

	// La scheda dice a ognuno che cosa può fare.
	lockOf := func(u *user, k string) map[string]any {
		return cObj(cObj(cObj(u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["demand"])["locks"])[k])
	}
	if l := lockOf(e.dm, "unit"); l["correctable"] != true || l["by_admin"] != nil {
		t.Fatalf("unità per il demand manager: %v", l)
	}
	if l := lockOf(e.cur, "unit"); l["correctable"] != nil || len(cList(l["correct_by"])) != 2 {
		t.Fatalf("unità per chi non ha il ruolo: %v", l)
	}
	if l := lockOf(e.dm, "driver"); l["correctable"] != nil {
		t.Fatalf("il driver non è correggibile: %v", l)
	}
	if got := e.cur.do("PATCH", path, map[string]any{"requesting_unit_id": second}, http.StatusUnprocessableEntity); got["code"] != "validation.field_locked_roles" {
		t.Fatalf("correzione senza ruolo: %v", got)
	}
	// Un dato non correggibile ferma tutta la modifica.
	e.dm.withReason("PATCH", path, map[string]any{"requesting_unit_id": second, "driver": "risk"}, "errore", http.StatusUnprocessableEntity)

	// Senza motivo il server dice che cosa cambia, che effetto ha e chi lo saprà.
	got := e.dm.do("PATCH", path, map[string]any{"requesting_unit_id": second}, http.StatusUnprocessableEntity)
	p := params(got)
	change := cObj(cList(p["changes"])[0])
	if got["code"] != "validation.correction_reason" || cObj(change["from"])["label"] != "Vendite" || cObj(change["to"])["label"] != "Sinistri" ||
		cObj(change["effect"])["key"] != "unit" {
		t.Fatalf("richiesta del motivo: %v", got)
	}
	told := []string{}
	for _, n := range cList(p["told"]) {
		told = append(told, cStr(n))
	}
	if !slices.Contains(told, "sponsor") || !slices.Contains(told, "fin") || slices.Contains(told, "dm") {
		t.Fatalf("chi viene avvisato: %v", told)
	}

	before := state(t, e.dm, key)
	e.dm.withReason("PATCH", path, map[string]any{"requesting_unit_id": second}, "unità scelta per errore", http.StatusNoContent)
	if s := state(t, e.dm, key); s != before {
		t.Fatalf("la correzione ha cambiato fase: %s → %s", before, s)
	}
	h := historyOf(e.dm, id, "field", "correction")
	if len(h) != 1 {
		t.Fatalf("voci di correzione: %v", h)
	}
	a, r := cObj(h[0]["added"]), cObj(h[0]["removed"])
	if a["label"] != "Sinistri" || r["label"] != "Vendite" || a["reason"] != "unità scelta per errore" || a["phase"] != before {
		t.Fatalf("storia della correzione: %v %v", a, r)
	}
	for name, u := range map[string]*user{"sponsor": e.sponsor, "finanza": e.fin} {
		if n := correctionNotes(u); len(n) != 1 || n[0] != "Unità richiedente|unità scelta per errore" {
			t.Fatalf("avviso a %s: %v", name, n)
		}
	}
	if n := correctionNotes(e.dm); len(n) != 0 {
		t.Fatalf("avviso a chi ha corretto: %v", n)
	}
	if n := auditCount(t, e.ondataEnv, "element.correct_field"); n != 1 {
		t.Fatalf("correzione nel registro: %d", n)
	}

	// Tolta la scelta si torna indietro di nuovo.
	e.admin.do("PUT", set, map[string]any{"roles": []string{}}, http.StatusOK)
	e.dm.withReason("PATCH", path, map[string]any{"requesting_unit_id": first}, "ripensamento", http.StatusUnprocessableEntity)
}

// Quando l'organizzazione ferma la richiesta in portafoglio, un dato correggibile si corregge lo stesso:
// gli altri restano fermi, anche se arrivano insieme.
func TestLockCorrectionInFrozenPortfolio(t *testing.T) {
	e := newBlocksEnv(t, "correzionifermo")
	key, id := e.approved("Archivio polizze")
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `insert into demand_settings (tenant_id, freeze_after_portfolio) values (app_tenant(), true)
			on conflict (tenant_id) do update set freeze_after_portfolio = true`)
		return err
	})
	if e.dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["frozen"] != true {
		t.Skip("in questo processo la fase non è in portafoglio")
	}
	path := "/api/v1/demand/requests/" + id
	e.admin.do("PUT", "/api/v1/types/business_request/locks/driver/correction", map[string]any{"roles": []string{"demand_manager"}}, http.StatusOK)
	e.dm.withReason("PATCH", path, map[string]any{"driver": "risk"}, "motivazione sbagliata", http.StatusNoContent)
	e.dm.withReason("PATCH", path, map[string]any{"driver": "efficiency", "desired_date": "2027-05-01"}, "due cose", http.StatusUnprocessableEntity)
	e.dm.withReason("PATCH", path, map[string]any{"desired_date": "2027-05-01"}, "data", http.StatusUnprocessableEntity)
}

// Un campo aggiunto dall'organizzazione si corregge con le stesse regole, si esporta con la sua scelta, e la
// versione del processo la può portare con sé.
func TestLockCorrectionCustomField(t *testing.T) {
	e := newBlocksEnv(t, "correzionicampo")
	e.admin.do("POST", "/api/v1/fields", map[string]any{"key": "sede", "name": "Sede", "data_type": "enum",
		"options": []any{map[string]any{"name": "Milano"}, map[string]any{"name": "Trieste"}}}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/fields/sede/types/business_request", map[string]any{}, http.StatusOK)
	key, id := e.request("Badge", 2_000_000)
	opts := map[string]string{}
	for _, c := range cList(e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["custom_fields"]) {
		if m := cObj(c); m["key"] == "sede" {
			for _, o := range cList(m["options"]) {
				opts[cStr(cObj(o)["name"])] = cStr(cObj(o)["id"])
			}
		}
	}
	body := func(city string) map[string]any {
		v := e.admin.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["element"].(map[string]any)["version"]
		return map[string]any{"version": v, "fields": map[string]any{"sede": opts[city]}}
	}
	e.dm.do("PATCH", "/api/v1/elements/"+id, body("Milano"), http.StatusOK)
	e.admin.do("PUT", "/api/v1/types/business_request/locks/sede", map[string]any{"until": "Valutazione"}, http.StatusOK)
	e.dm.do("PATCH", "/api/v1/elements/"+id, body("Trieste"), http.StatusUnprocessableEntity)
	e.admin.do("PUT", "/api/v1/types/business_request/locks/sede/correction", map[string]any{"roles": []string{"demand_manager"}}, http.StatusOK)

	got := e.dm.do("PATCH", "/api/v1/elements/"+id, body("Trieste"), http.StatusUnprocessableEntity)
	if c := cObj(cList(params(got)["changes"])[0]); got["code"] != "validation.correction_reason" || cObj(c["from"])["label"] != "Milano" || cObj(c["to"])["label"] != "Trieste" {
		t.Fatalf("richiesta del motivo: %v", got)
	}
	e.dm.withReason("PATCH", "/api/v1/elements/"+id, body("Trieste"), "sede sbagliata", http.StatusOK)
	h := historyOf(e.dm, id, "field", "correction")
	if len(h) != 1 || cObj(h[0]["added"])["label"] != "Trieste" || cObj(h[0]["removed"])["label"] != "Milano" {
		t.Fatalf("storia: %v", h)
	}
	// La correzione non si ripete come modifica qualsiasi.
	if n := historyOf(e.dm, id, "field", "fields.sede"); len(n) != 1 {
		t.Fatalf("modifiche normali del campo: %v", n)
	}
	if x := e.admin.raw("/api/v1/fields/export", http.StatusOK); !strings.Contains(strings.Join(strings.Fields(x), ""), `"correct_by":["demand_manager"]`) {
		t.Fatalf("la scelta non è nel file esportato: %s", x)
	}
}

// La versione del processo porta con sé chi corregge i dati bloccati: finché non è in vigore non vale, e un
// ruolo che non esiste non si pubblica.
func TestLockCorrectionWithProcessVersion(t *testing.T) {
	e := newBlocksEnv(t, "correzioniversione")
	draft := func(role string) {
		t.Helper()
		def := cObj(e.admin.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)["current"])
		e.admin.do("PUT", "/api/v1/processes/demand_standard/draft", map[string]any{"definition": def,
			"changes": map[string]any{"corrections": map[string]any{"unit": []string{role}}}}, http.StatusOK)
	}
	correctBy := func() int {
		for _, it := range cList(e.admin.do("GET", "/api/v1/types/business_request/locks", nil, http.StatusOK)["items"]) {
			if m := cObj(it); m["key"] == "unit" {
				return len(cList(m["correct_by"]))
			}
		}
		return -1
	}
	publish := func(want int) {
		t.Helper()
		e.admin.do("POST", "/api/v1/processes/demand_standard/publish", map[string]any{"notes": "correzioni"}, want)
	}
	draft("ruolo_che_non_esiste")
	publish(http.StatusUnprocessableEntity)
	draft("pmo")
	if n := correctBy(); n != 0 {
		t.Fatalf("la bozza vale già: %d", n)
	}
	publish(http.StatusOK)
	if n := correctBy(); n != 1 {
		t.Fatalf("scelta pubblicata: %d", n)
	}
}

// Il budget già collegato resta all'unità di prima: chi corregge lo legge prima di confermare, anche se non può
// leggere da quale stanziamento attinge.
func TestLockCorrectionTellsLinkedBudget(t *testing.T) {
	e := newBlocksEnv(t, "correzionibudget")
	first, second := e.twoUnits()
	key, id := e.request("Preventivatore", 4_000_000)
	path := "/api/v1/demand/requests/" + id
	e.dm.do("PATCH", path, map[string]any{"requesting_unit_id": first}, http.StatusNoContent)
	budgetApprovato(t, id)
	e.tx(func(tx pgx.Tx) error {
		var alloc string
		err := tx.QueryRow(context.Background(), `with p as (
				insert into budget_periods (tenant_id, fiscal_year_id, name, ordinal, start_date, end_date)
				select app_tenant(), f.id, 'Anno intero', 99, f.start_date, f.end_date from fiscal_years f
				where f.id = (select fiscal_year_id from budgets where element_id = $1 limit 1) returning id),
			r as (insert into budget_allocations (tenant_id, period_id, kind, name) select app_tenant(), p.id, 'root', 'Azienda' from p returning id, period_id),
			a as (insert into budget_allocations (tenant_id, period_id, parent_id, kind, org_unit_id) select app_tenant(), r.period_id, r.id, 'unit', $2 from r returning id)
			select id::text from a`, id, first).Scan(&alloc)
		if err != nil {
			return err
		}
		n, err := tx.Exec(context.Background(), `update budgets set allocation_id = $2 where element_id = $1`, id, alloc)
		if err == nil && n.RowsAffected() != 1 {
			t.Fatalf("budget collegati: %d", n.RowsAffected())
		}
		return err
	})
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	e.approveAll(key)
	e.admin.do("PUT", "/api/v1/types/business_request/locks/unit/correction", map[string]any{"roles": []string{"demand_manager"}}, http.StatusOK)
	got := e.dm.do("PATCH", path, map[string]any{"requesting_unit_id": second}, http.StatusUnprocessableEntity)
	effect := cObj(cObj(cList(params(got)["changes"])[0])["effect"])
	if effect["key"] != "unit_linked" || len(cList(effect["names"])) != 0 {
		t.Fatalf("effetto per chi non legge gli stanziamenti: %v", got)
	}
	got = e.admin.do("PATCH", path, map[string]any{"requesting_unit_id": second}, http.StatusUnprocessableEntity)
	effect = cObj(cObj(cList(params(got)["changes"])[0])["effect"])
	if names := cList(effect["names"]); effect["key"] != "unit_linked" || len(names) != 1 || names[0] != "Vendite" {
		t.Fatalf("effetto per chi li legge: %v", got)
	}
}
