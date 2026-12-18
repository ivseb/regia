//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// DevSecOps: giudicare le correzioni. Il correttore manda il resoconto; la politica
// lo trasforma in un verdetto con i motivi; Regia ricontrolla da sé sulla scansione e sullo
// SBOM della nuova versione; il giallo e il rosso aspettano la firma e il cancello di rilascio
// blocca la versione finché non c'è; una correzione che rompe si ritira; Renovate legge i
// pacchetti da non toccare; il debito degli override si apre e si chiude.
func TestDevsecopsCorrezioni(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "fix-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Correzioni", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision})
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string, roles ...string) {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	add("lead", "editor")
	add("lettore", "viewer")
	add("sic1", "devsecops_admin")
	add("sic2", "devsecops_admin")

	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	work.Register(eng)
	rk := risk.Register(eng, ap)
	dso := devsecops.Register(eng, nil)
	var clock atomic.Int64
	clock.Store(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).Unix())
	now := func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	dso.Now, rk.Now = now, now
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, lead, lettore, sic1, sic2 := u("admin"), u("lead"), u("lettore"), u("sic1"), u("sic2")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	const V = "/api/v1/devsecops/vuln"

	// --- Catalogo: ORD (criticità alta) del team Ordini, guidato da `lead`.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": lead.member}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;Ordini;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)

	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	gateTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Gate", "scopes": []string{"devsecops.gate"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any, want int) map[string]any {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		return bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/"+path, body, want)
	}
	orders := map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}
	push("releases", map[string]any{"service": orders, "version": "1.0.0", "environment": "prod", "at": "2026-11-30T09:00:00Z"}, http.StatusAccepted)
	const cveA, cveB, cveC = "CVE-2026-50001", "CVE-2026-50002", "CVE-2026-50003"
	vuln := func(id, sev, pkg string) map[string]any {
		return map[string]any{"id": id, "severity": sev, "package": pkg, "version": "1.0.0", "layer": "app"}
	}
	report := func(version string, vulns ...any) {
		t.Helper()
		push("vuln-reports", map[string]any{"service": orders, "version": version, "scanner": "grype", "scanned_at": now().Format(time.RFC3339), "vulnerabilities": vulns}, http.StatusAccepted)
	}
	sbom := func(version string, comps map[string]string) {
		t.Helper()
		var cs []any
		for n, v := range comps {
			cs = append(cs, map[string]any{"type": "library", "name": n, "version": v, "purl": "pkg:npm/" + n + "@" + v})
		}
		push("sboms", map[string]any{"service": orders, "version": version, "document": map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.5", "components": cs}}, http.StatusAccepted)
	}
	report("1.0.0", vuln(cveA, "critical", "lodash"), vuln(cveB, "high", "express"))
	sbom("1.0.0", map[string]string{"lodash": "4.17.20", "express": "4.19.2", "debug": "4.3.4"})

	// --- Politica: quella predefinita; solo chi configura la cambia; la tabella va compilata tutta.
	pol := admin.do("GET", V+"/config/fix-policy", nil, http.StatusOK)
	if p := obj(pol["policy"]); obj(obj(p["matrix"])["override"])["critical"] != "red" || obj(obj(p["matrix"])["update"])["critical"] != "green" ||
		p["approvers"] != "security" || p["require_tests"] != true {
		t.Fatalf("politica predefinita: %s", jsonString(pol))
	}
	policy := obj(pol["policy"])
	lettore.do("PUT", V+"/config/fix-policy", policy, http.StatusForbidden)
	broken := map[string]any{}
	for k, v := range policy {
		broken[k] = v
	}
	broken["matrix"] = map[string]any{"update": map[string]any{"low": "green"}}
	if r := admin.do("PUT", V+"/config/fix-policy", broken, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.fix_matrix" {
		t.Fatalf("tabella incompleta: %s", jsonString(r))
	}

	fix := func(body map[string]any, want int) map[string]any {
		t.Helper()
		body["service"] = orders
		return push("fix-attempts", body, want)
	}
	detail := func(ref string) map[string]any {
		t.Helper()
		return admin.do("GET", V+"/fixes/"+ref, nil, http.StatusOK)
	}
	codes := func(d map[string]any) []string {
		var out []string
		for _, r := range list(d["reasons"]) {
			out = append(out, obj(r)["code"].(string))
		}
		return out
	}

	// --- FX-1: aggiornamento diretto di lodash, prove e copertura invariate: verde.
	fix(map[string]any{"ref": "fix/lodash", "base_version": "1.0.0", "version": "1.0.1", "status": "invalido"}, http.StatusUnprocessableEntity)
	if r := fix(map[string]any{"ref": "fix/lodash", "status": "ready", "changes": []any{map[string]any{"package": "lodash", "strategy": "a caso"}}},
		http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.fix_strategy" {
		t.Fatalf("strada non valida: %s", jsonString(r))
	}
	fx1 := map[string]any{"ref": "fix/lodash", "base_version": "1.0.0", "version": "1.0.1", "status": "ready", "engine": "correttore", "url": "https://git.example.test/mr/1",
		"changes":  []any{map[string]any{"package": "lodash", "from": "4.17.20", "to": "4.17.21", "strategy": "direct"}},
		"checks":   []any{map[string]any{"name": "test", "before": "passed", "after": "passed"}},
		"tests":    map[string]any{"before": 120, "after": 120},
		"coverage": map[string]any{"before": 80, "after": 79.5},
		"fixed":    []any{strings.ToLower(cveA)}}
	rc := fix(fx1, http.StatusAccepted)
	if res := obj(rc["result"]); res["created"] != true || !strings.Contains(res["summary"].(string), "FX-1") || !strings.Contains(res["summary"].(string), "verde") {
		t.Fatalf("ricevuta del resoconto: %s", jsonString(rc))
	}
	d1 := detail("fx-1")
	if d1["verdict"] != "green" || d1["recheck"] != "pending" || d1["approval"] != "none" || len(list(d1["findings"])) != 1 ||
		!slices.Contains(codes(d1), "recheck_pending") || d1["strategy"] != "update" {
		t.Fatalf("correzione verde in attesa del ricontrollo: %s", jsonString(d1))
	}
	// La scansione di 1.0.1 conferma; lo SBOM mostra anche debug cambiata e non dichiarata: giallo.
	report("1.0.1", vuln(cveB, "high", "express"))
	if d := detail("FX-1"); d["recheck"] != "ok" || !slices.Contains(codes(d), "recheck_ok") || d["verdict"] != "green" {
		t.Fatalf("ricontrollo confermato: %s", jsonString(d))
	}
	sbom("1.0.1", map[string]string{"lodash": "4.17.21", "express": "4.19.2", "debug": "4.3.5"})
	d1 = detail("FX-1")
	if d1["verdict"] != "yellow" || !slices.Contains(codes(d1), "undeclared") || d1["approval"] != "pending" || num(d1["approvals_needed"]) != 1 ||
		d1["approval_asked_at"] == nil || d1["can_decide"] != true {
		t.Fatalf("libreria non dichiarata: %s", jsonString(d1))
	}
	// «da firmare (0 di 1)» dice anche da chi (il ruolo), non solo quante firme.
	if d1["sign_by"] != "security" {
		t.Fatalf("chi firma il giallo: %v", d1["sign_by"])
	}

	// --- Cancello: la versione 1.0.1 aspetta la firma di FX-1.
	rule := map[string]any{"kind": "vulnerabilities", "enabled": true, "level": "block", "params": map[string]any{"severity": "critical", "max": 0}}
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "rules": []any{rule}, "override_enabled": false, "override_hours": 24}, http.StatusOK)
	gate := func(version string, want int) string {
		t.Helper()
		g := bearerDo(t, srv.URL, gateTok, "POST", "/api/v1/devsecops/gate", map[string]any{"format": "regia.devsecops/v1", "application": "ORD",
			"service": "orders-api", "environment": "prod", "version": version}, want)
		var msgs []string
		for _, r := range list(g["reasons"]) {
			msgs = append(msgs, obj(r)["message"].(string))
		}
		return strings.Join(msgs, " | ")
	}
	if m := gate("1.0.1", http.StatusConflict); !strings.Contains(m, "FX-1 (gialla, aspetta la firma)") {
		t.Fatalf("cancello con la correzione da firmare: %s", m)
	}
	// Con la politica predefinita il giallo lo firma solo la sicurezza.
	if r := lead.do("POST", V+"/fixes/FX-1/decision", map[string]any{"decision": "approved"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.fix_cannot_decide" {
		t.Fatalf("il referente firma il giallo: %s", jsonString(r))
	}
	policy["approvers"], policy["red_two_people"] = "security_or_lead", true
	if r := admin.do("PUT", V+"/config/fix-policy", policy, http.StatusOK); obj(obj(r["policy"])["policy"])["approvers"] != "security_or_lead" {
		t.Fatalf("politica salvata: %s", jsonString(r))
	}
	lettore.do("POST", V+"/fixes/FX-1/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	if d := lead.do("POST", V+"/fixes/FX-1/decision", map[string]any{"decision": "approved", "note": "debug è una patch"}, http.StatusOK); d["approval"] != "none" ||
		d["approved_level"] != "yellow" || len(list(d["decisions"])) != 1 {
		t.Fatalf("firma del referente: %s", jsonString(d))
	}
	if r := lead.do("POST", V+"/fixes/FX-1/decision", map[string]any{"decision": "approved"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.fix_not_pending" {
		t.Fatalf("firma ripetuta: %s", jsonString(r))
	}
	if m := gate("1.0.1", http.StatusOK); strings.Contains(m, "FX-1") {
		t.Fatalf("cancello dopo la firma: %s", m)
	}

	// --- FX-2: override di express che rompe le prove e la copertura: rosso, con quattro motivi.
	fx2 := map[string]any{"ref": "fix/express", "base_version": "1.0.0", "version": "1.0.2", "status": "ready", "engine": "correttore",
		"changes":  []any{map[string]any{"package": "express", "from": "4.19.2", "to": "4.21.0", "strategy": "override", "parent": "body-parser"}},
		"checks":   []any{map[string]any{"name": "test", "before": "passed", "after": "failed"}},
		"tests":    map[string]any{"before": 120, "after": 110},
		"coverage": map[string]any{"before": 80, "after": 70},
		"fixed":    []any{cveB}}
	fix(fx2, http.StatusAccepted)
	d2 := detail("FX-2")
	for _, c := range []string{"strategy", "regression", "tests_fewer", "coverage"} {
		if !slices.Contains(codes(d2), c) {
			t.Fatalf("motivo %s mancante: %s", c, jsonString(d2))
		}
	}
	if d2["verdict"] != "red" || num(d2["approvals_needed"]) != 2 || d2["sign_by"] != "security" {
		t.Fatalf("correzione rossa: %s", jsonString(d2))
	}
	// La scansione di 1.0.2: express c'è ancora e arriva una critica nuova.
	report("1.0.2", vuln(cveB, "high", "express"), vuln(cveC, "critical", "qs"))
	d2 = detail("FX-2")
	if d2["recheck"] != "mismatch" || !slices.Contains(codes(d2), "claim_mismatch") || !slices.Contains(codes(d2), "introduced") {
		t.Fatalf("ricontrollo smentito: %s", jsonString(d2))
	}
	if r := lead.do("POST", V+"/fixes/FX-2/decision", map[string]any{"decision": "approved"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.fix_red_security" {
		t.Fatalf("il referente firma il rosso: %s", jsonString(r))
	}
	if d := sic1.do("POST", V+"/fixes/FX-2/decision", map[string]any{"decision": "approved"}, http.StatusOK); d["approval"] != "pending" || num(d["approvals"]) != 1 {
		t.Fatalf("prima firma del rosso: %s", jsonString(d))
	}
	if r := sic1.do("POST", V+"/fixes/FX-2/decision", map[string]any{"decision": "approved"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.fix_same_person" {
		t.Fatalf("stessa persona due volte: %s", jsonString(r))
	}
	sic2.do("POST", V+"/fixes/FX-2/decision", map[string]any{"decision": "rejected"}, http.StatusUnprocessableEntity) // senza nota
	if d := sic2.do("POST", V+"/fixes/FX-2/decision", map[string]any{"decision": "rejected", "note": "Override su una transitiva: aggiornare body-parser"},
		http.StatusOK); d["approval"] != "rejected" {
		t.Fatalf("correzione respinta: %s", jsonString(d))
	}
	if m := gate("1.0.2", http.StatusConflict); !strings.Contains(m, "FX-2 (rossa, respinta)") {
		t.Fatalf("cancello con la correzione respinta: %s", m)
	}

	// --- Elenco: la respinta e quella firmata; le «da firmare» sono zero.
	if l := admin.do("GET", V+"/fixes", nil, http.StatusOK); num(l["total"]) != 2 {
		t.Fatalf("elenco delle correzioni: %s", jsonString(l))
	}
	if l := admin.do("GET", V+"/fixes?status=pending", nil, http.StatusOK); num(l["total"]) != 0 {
		t.Fatalf("correzioni da firmare: %s", jsonString(l))
	}

	// --- Renovate: i pacchetti delle correzioni in corso non si toccano.
	locks := bearerDo(t, srv.URL, pipeTok, "GET", "/api/v1/devsecops/fix-locks?repository=SHOP/orders-api", nil, http.StatusOK)
	rules := list(obj(locks["renovate"])["packageRules"])
	if len(list(locks["locks"])) != 2 || len(rules) != 1 || len(list(obj(rules[0])["matchPackageNames"])) != 2 || obj(rules[0])["enabled"] != false {
		t.Fatalf("pacchetti bloccati: %s", jsonString(locks))
	}
	bearerDo(t, srv.URL, pipeTok, "GET", "/api/v1/devsecops/fix-locks", nil, http.StatusUnprocessableEntity)

	// --- Ritiro: FX-1 ha rotto il checkout in produzione. Il CI non la rimette in gioco.
	lettore.do("POST", V+"/fixes/FX-1/withdraw", map[string]any{"note": "rotto"}, http.StatusForbidden)
	lead.do("POST", V+"/fixes/FX-1/withdraw", map[string]any{}, http.StatusUnprocessableEntity)
	if d := lead.do("POST", V+"/fixes/FX-1/withdraw", map[string]any{"note": "Il checkout non risponde con lodash 4.17.21"}, http.StatusOK); d["status"] != "withdrawn" ||
		d["can_withdraw"] != false {
		t.Fatalf("correzione ritirata: %s", jsonString(d))
	}
	fx1["status"] = "released"
	fix(fx1, http.StatusAccepted)
	if d := detail("FX-1"); d["status"] != "withdrawn" {
		t.Fatalf("il CI rimette in gioco la ritirata: %s", jsonString(d))
	}
	if r := lead.do("POST", V+"/fixes/FX-1/withdraw", map[string]any{"note": "di nuovo"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.fix_not_withdrawable" {
		t.Fatalf("ritiro ripetuto: %s", jsonString(r))
	}
	if l := admin.do("GET", V+"/fixes?status=withdrawn", nil, http.StatusOK); num(l["total"]) != 1 || obj(list(l["items"])[0])["code"] != "FX-1" {
		t.Fatalf("correzioni ritirate: %s", jsonString(l))
	}
	locks = bearerDo(t, srv.URL, pipeTok, "GET", "/api/v1/devsecops/fix-locks?service=orders-api", nil, http.StatusOK)
	if l := list(locks["locks"]); len(l) != 1 || obj(l[0])["package"] != "express" {
		t.Fatalf("pacchetti bloccati dopo il ritiro: %s", jsonString(locks))
	}

	// --- Debito degli override: si apre quando l'override entra nel ramo principale...
	fx2["status"] = "merged"
	fix(fx2, http.StatusAccepted)
	debts := list(admin.do("GET", V+"/override-debts", nil, http.StatusOK)["items"])
	if len(debts) != 1 || obj(debts[0])["package"] != "express" || obj(debts[0])["fix"] != "FX-2" {
		t.Fatalf("debito degli override: %s", jsonString(debts))
	}
	// ...e si chiude solo quando un resoconto dice che nei file non c'è più.
	fix(map[string]any{"ref": "chore/body-parser", "base_version": "1.0.2", "version": "1.0.3", "status": "proposed",
		"changes": []any{map[string]any{"package": "body-parser", "from": "1.20.2", "to": "1.20.3", "strategy": "parent"}}}, http.StatusAccepted)
	if l := list(admin.do("GET", V+"/override-debts", nil, http.StatusOK)["items"]); len(l) != 1 {
		t.Fatalf("debito chiuso senza dirlo: %s", jsonString(l))
	}
	fix(map[string]any{"ref": "chore/body-parser", "base_version": "1.0.2", "version": "1.0.3", "status": "merged", "overrides": []any{},
		"changes": []any{map[string]any{"package": "body-parser", "from": "1.20.2", "to": "1.20.3", "strategy": "parent"}},
		"tests":   map[string]any{"before": 120, "after": 121}}, http.StatusAccepted)
	if l := list(admin.do("GET", V+"/override-debts", nil, http.StatusOK)["items"]); len(l) != 0 {
		t.Fatalf("debito non chiuso: %s", jsonString(l))
	}

	// --- Cruscotto e dettaglio della vulnerabilità.
	dash := admin.do("GET", V+"/dashboard", nil, http.StatusOK)
	if f := obj(dash["fixes"]); num(f["total"]) != 3 || num(f["withdrawn"]) != 1 || num(f["red"]) != 1 || num(f["pending"]) != 0 || num(f["override_debts"]) != 0 {
		t.Fatalf("correzioni nel cruscotto: %s", jsonString(dash["fixes"]))
	}
	var findA string
	for _, x := range list(admin.do("GET", V+"/items?stage=all&cve="+cveA, nil, http.StatusOK)["items"]) {
		findA = obj(x)["id"].(string)
	}
	va := admin.do("GET", V+"/items/"+findA, nil, http.StatusOK)
	if f := list(va["fixes"]); len(f) != 1 || obj(f[0])["code"] != "FX-1" {
		t.Fatalf("correzioni nel dettaglio della vulnerabilità: %s", jsonString(va["fixes"]))
	}
	kinds := map[string]int{}
	for _, e := range list(va["events"]) {
		kinds[obj(e)["kind"].(string)]++
	}
	if kinds["fix_attempt"] < 1 || kinds["fix_decision"] != 1 || kinds["fix_withdrawn"] != 1 {
		t.Fatalf("eventi della vulnerabilità: %v", kinds)
	}

	// --- Registro.
	var audits int
	if err := d.Owner.QueryRow(ctx, `select count(distinct action) from audit_log where tenant_id = $1 and action in
		('devsecops.fix_attempt', 'devsecops.fix_policy', 'devsecops.fix_decision', 'devsecops.fix_withdraw')`, ten.TenantID).Scan(&audits); err != nil || audits != 4 {
		t.Fatalf("registro: %d %v", audits, err)
	}
}
