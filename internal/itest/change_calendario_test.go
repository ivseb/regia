package itest

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Il calendario dei change: blocchi (condivisi e di regola), sedute del CAB e dei CAB ristretti, change con
// finestra e i tre conflitti. Il tipo «change» lo costruisce un altro agente: qui due richieste di demand e
// un terzo elemento fanno da change, cambiando il loro tipo in «change» con una scrittura diretta.
func TestChangeCalendario(t *testing.T) {
	e := newChgEnv(t, "chgcal")
	admin := e.admin
	list, obj := cList, cObj
	day := time.Now().UTC().AddDate(0, 0, 14)
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	d := func(n int) string { return day.AddDate(0, 0, n).Format(time.DateOnly) }
	at := func(n, h int) string {
		return day.AddDate(0, 0, n).Add(time.Duration(h) * time.Hour).Format(time.RFC3339)
	}
	cal := func(from, to string) map[string]any {
		t.Helper()
		return admin.do("GET", "/api/v1/changes/calendar?from="+from+"&to="+to, nil, http.StatusOK)
	}

	// Senza il tipo «change» il calendario è vuoto ma valido.
	c0 := cal(d(-3), d(20))
	if len(list(c0["changes"])) != 0 || len(list(c0["conflicts"])) != 0 || c0["blackouts"] == nil || c0["meetings"] == nil {
		t.Fatalf("calendario vuoto: %v", c0)
	}
	admin.do("GET", "/api/v1/changes/calendar?from=2026-13-01&to=2026-12-31", nil, http.StatusUnprocessableEntity)
	admin.do("GET", "/api/v1/changes/calendar?from=2026-12-31&to=2026-12-01", nil, http.StatusUnprocessableEntity)
	e.ci.do("GET", "/api/v1/changes/calendar?from="+d(0)+"&to="+d(5), nil, http.StatusForbidden)

	// --- Blocchi: uno condiviso, uno dentro la regola del gate di prod.
	admin.do("POST", "/api/v1/changes/blackouts", map[string]any{"from": d(5), "to": d(6), "label": "Chiusura contabile"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "warn", "rules": []any{map[string]any{"kind": "window", "enabled": true, "level": "warn",
		"params": map[string]any{"days": []int{}, "from": "00:00", "to": "00:00", "timezone": "Europe/Rome", "blackouts": []any{map[string]any{"from": d(8), "to": d(8), "label": "Inventario"}}}}}}, http.StatusOK)
	bo := list(cal(d(-3), d(20))["blackouts"])
	if len(bo) != 2 || obj(bo[0])["source"] != "shared" || obj(bo[1])["source"] != "rule" || obj(bo[1])["label"] != "Inventario" || list(obj(bo[1])["environments"])[0] != "prod" {
		t.Fatalf("blocchi: %v", bo)
	}
	if bo := list(cal(d(9), d(20))["blackouts"]); len(bo) != 0 {
		t.Fatalf("blocchi fuori intervallo: %v", bo)
	}

	// --- Sedute: del CAB, del CAB ristretto, di un altro organo e una annullata.
	var cab, cabR, steer string
	for _, b := range []struct {
		kind string
		out  *string
	}{{"cab", &cab}, {"cab_emergenza", &cabR}, {"steering", &steer}} {
		if err := e.d.Owner.QueryRow(e.ctx, `insert into governance_bodies (tenant_id, name, kind) values ($1, $2, $3) returning id::text`, e.ten.TenantID, "Organo "+b.kind, b.kind).Scan(b.out); err != nil {
			t.Fatal(err)
		}
	}
	meet := func(body, when, status string) {
		e.exec(`insert into meetings (tenant_id, body_id, scheduled_at, status) values ($1, $2, $3, $4)`, e.ten.TenantID, body, when, status)
	}
	meet(cab, at(2, 10), "planned")
	meet(cabR, at(3, 10), "planned")
	meet(steer, at(3, 11), "planned")
	meet(cab, at(4, 10), "cancelled")
	ms := list(cal(d(-3), d(20))["meetings"])
	if len(ms) != 2 || obj(ms[0])["kind"] != "cab" || obj(ms[0])["emergency"] != false || obj(ms[1])["kind"] != "cab_emergenza" || obj(ms[1])["emergency"] != true {
		t.Fatalf("sedute: %v", ms)
	}

	// --- Change: tre elementi di tipo «change» con finestra; due sulla stessa applicazione si sovrappongono.
	e.exec(`insert into element_types (tenant_id, key, name, module) values ($1, 'change', 'Change', 'devsecops')`, e.ten.TenantID)
	e.exec(`insert into relation_types (tenant_id, key, outward_name, inward_name) values ($1, 'riguarda', 'riguarda', 'riguardato da')`, e.ten.TenantID)
	for _, n := range []string{"CHG-W-1", "CHG-W-2", "CHG-W-3"} {
		e.exec(`update elements set type_id = (select id from element_types where tenant_id = $1 and key = 'change') where tenant_id = $1 and id = $2`, e.ten.TenantID, e.el[n])
	}
	appID := ""
	if err := e.d.Owner.QueryRow(e.ctx, `select element_id::text from ext_application where tenant_id = $1 and code = 'POL'`, e.ten.TenantID).Scan(&appID); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"CHG-W-1", "CHG-W-2"} {
		e.exec(`insert into relations (tenant_id, type_id, source_id, target_id) values ($1, (select id from relation_types where tenant_id = $1 and key = 'riguarda'), $2, $3)`, e.ten.TenantID, e.el[n], appID)
	}
	// CHG-W-1: normale, non autorizzato, finestra dentro il blocco condiviso (senza seduta del CAB prima? c'è quella di d+2: nessun conflitto di seduta).
	e.setChange("CHG-W-1", "Normale", at(5, 20), at(5, 23), "", false)
	// CHG-W-2: sovrapposto a CHG-W-1 sulla stessa applicazione.
	e.setChange("CHG-W-2", "Standard", at(5, 22), at(6, 1), "", true)
	// CHG-W-3: normale non autorizzato, finestra tra 12 giorni: la seduta del CAB è prima, ma una finestra lontana senza seduta: vedi sotto.
	e.setChange("CHG-W-3", "Normale", at(12, 9), at(12, 11), "", false)
	c := cal(d(-3), d(20))
	chs := list(c["changes"])
	if len(chs) != 3 {
		t.Fatalf("change nel calendario: %v", chs)
	}
	first := obj(chs[0])
	if first["key"] != e.keyOf("CHG-W-1") || first["class"] != "normale" || first["authorized"] != false || len(list(first["applications"])) != 1 || obj(list(first["applications"])[0])["code"] != "POL" {
		t.Fatalf("primo change: %v", first)
	}
	if obj(chs[1])["authorized"] != true || obj(chs[1])["class"] != "standard" {
		t.Fatalf("secondo change: %v", chs[1])
	}
	kinds := map[string][]string{}
	for _, x := range list(c["conflicts"]) {
		kinds[obj(x)["kind"].(string)] = append(kinds[obj(x)["kind"].(string)], obj(x)["message"].(string))
	}
	if len(kinds["blackout"]) != 2 || len(kinds["overlap"]) != 1 {
		t.Fatalf("conflitti: %v", kinds)
	}
	if !strings.Contains(kinds["overlap"][0], "sull'applicazione POL") {
		t.Fatalf("sovrapposizione: %v", kinds["overlap"])
	}
	// CHG-W-3 ha la seduta del CAB prima della finestra (d+2): nessun conflitto «senza seduta». Lo stesso vale per CHG-W-1.
	if len(kinds["no_meeting"]) != 0 {
		t.Fatalf("seduta presente: %v", kinds["no_meeting"])
	}
	// Senza sedute future del CAB, i due change normali non autorizzati sono segnalati; l'autorizzato no.
	e.exec(`update meetings set status = 'cancelled' where tenant_id = $1`, e.ten.TenantID)
	kinds = map[string][]string{}
	for _, x := range list(cal(d(-3), d(20))["conflicts"]) {
		kinds[obj(x)["kind"].(string)] = append(kinds[obj(x)["kind"].(string)], obj(x)["message"].(string))
	}
	if len(kinds["no_meeting"]) != 2 {
		t.Fatalf("change normali senza seduta: %v", kinds)
	}
	// Un change chiuso non occupa più la finestra, e l'intervallo restringe i change mostrati.
	if n := len(list(cal(d(11), d(13))["changes"])); n != 1 {
		t.Fatalf("intervallo ristretto: %d", n)
	}
}

// keyOf è la chiave dell'elemento di un change.
func (e *chgEnv) keyOf(n string) string {
	var k string
	if err := e.d.Owner.QueryRow(e.ctx, `select ref from elements where tenant_id = $1 and id = $2`, e.ten.TenantID, e.el[n]).Scan(&k); err != nil {
		e.t.Fatal(err)
	}
	return k
}
