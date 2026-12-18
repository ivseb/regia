//go:build devtools

package itest

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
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

// DevSecOps: Renovate governato e campagne con ricette. La sicurezza apre una campagna
// su una CVE critica presente in cinque servizi: i bersagli si calcolano da soli (uno «non ci
// riguarda» per una dichiarazione VEX, uno già rilasciato, uno che aspetta la libreria interna a
// monte, uno con una correzione da firmare che usa una strada peggiore della ricetta); quando il
// monte rilascia la versione corretta chi lo usa passa a «da fare»; dopo la scadenza i bersagli
// aperti sono in ritardo. La configurazione di Renovate di un servizio è deterministica e blocca
// i pacchetti in correzione; il CI manda gli aggiornamenti aperti dal robot e Regia segnala quelli
// che litigano con una correzione o introducono un override. Il team legge e non agisce sugli altri.
func TestDevsecopsCampaigns(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "cmp-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Campagne", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision})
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
	add("sic", "devsecops_admin")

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
	admin, lead, lettore, sic := u("admin"), u("lead"), u("lettore"), u("sic")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	const V = "/api/v1/devsecops/vuln"

	// --- Catalogo: ORD (alta, team Ordini guidato da `lead`), WEB (bassa), LIB e BAT (medie).
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": lead.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Vetrina"}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;Ordini;Commercio elettronico\n" +
		"WEB;Vetrina web;bassa;no;pubblici;Vetrina;Commercio elettronico\n" +
		"LIB;Componenti condivisi;media;no;pubblici;Vetrina;Commercio elettronico\n" +
		"BAT;Elaborazioni notturne;media;no;pubblici;Vetrina;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	keys := map[string]string{}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		keys[obj(a)["code"].(string)] = obj(a)["key"].(string)
	}

	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any, want int) map[string]any {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		return bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/"+path, body, want)
	}
	svc := func(name, app string) map[string]any {
		return map[string]any{"name": name, "repository": "shop/" + name, "application": app}
	}
	orders, billing, web, uilib, batch := svc("orders-api", "ORD"), svc("billing", "ORD"), svc("web-shop", "WEB"), svc("ui-lib", "LIB"), svc("batch", "BAT")
	const cve, other = "CVE-2026-70001", "CVE-2026-70002"
	vuln := func(id, sev string) map[string]any {
		return map[string]any{"id": id, "severity": sev, "package": "minimatch", "version": "3.0.4", "fixed_in": "3.1.2", "layer": "app"}
	}
	report := func(s map[string]any, version string, vulns ...any) {
		t.Helper()
		if vulns == nil {
			vulns = []any{}
		}
		push("vuln-reports", map[string]any{"service": s, "version": version, "scanner": "grype", "scanned_at": now().Format(time.RFC3339), "vulnerabilities": vulns}, http.StatusAccepted)
	}
	var releases atomic.Int64
	release := func(s map[string]any, version string) {
		t.Helper()
		at := now().Add(-10*time.Hour + time.Duration(releases.Add(1))*time.Minute)
		push("releases", map[string]any{"service": s, "version": version, "environment": "prod", "at": at.Format(time.RFC3339)}, http.StatusAccepted)
	}
	sbom := func(s map[string]any, version string, comps ...string) {
		t.Helper()
		var cs []any
		for _, n := range comps {
			cs = append(cs, map[string]any{"type": "library", "name": n, "version": "1.0.0", "purl": "pkg:npm/" + n + "@1.0.0"})
		}
		push("sboms", map[string]any{"service": s, "version": version, "document": map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.5", "components": cs}}, http.StatusAccepted)
	}
	for _, s := range []map[string]any{orders, billing, web, uilib, batch} {
		release(s, "1.0.0")
		if s["name"] == "orders-api" {
			report(s, "1.0.0", vuln(cve, "critical"), map[string]any{"id": other, "severity": "high", "package": "express", "version": "4.19.2", "layer": "app"})
		} else {
			report(s, "1.0.0", vuln(cve, "critical"))
		}
	}
	sbom(web, "1.0.0", "react", "ui-lib", "minimatch")
	sbom(orders, "1.0.0", "express", "minimatch")

	// Prima della campagna: batch dichiara «non ci riguarda» (VEX), billing rilascia la versione corretta.
	admin.do("POST", V+"/statements", map[string]any{"cve": cve, "application": keys["BAT"], "status": "not_affected",
		"justification": "vulnerable_code_not_in_execute_path", "note": "Il percorso vulnerabile non viene mai eseguito", "until": now().AddDate(0, 0, 90).Format(time.DateOnly)}, http.StatusCreated)
	release(billing, "1.0.1")
	report(billing, "1.0.1")
	// orders-api: il correttore forza minimatch con un override (la ricetta dirà «aggiorna il padre»).
	push("fix-attempts", map[string]any{"service": orders, "ref": "fix/minimatch", "base_version": "1.0.0", "version": "1.0.1", "status": "ready", "engine": "correttore",
		"changes": []any{map[string]any{"package": "minimatch", "from": "3.0.4", "to": "3.1.2", "strategy": "override", "parent": "glob"}},
		"checks":  []any{map[string]any{"name": "test", "before": "passed", "after": "passed"}}, "tests": map[string]any{"before": 50, "after": 50},
		"fixed": []any{cve}}, http.StatusAccepted)

	// --- Ricette e permessi: il lettore e il referente non aprono campagne; una transitiva vuole il padre.
	camp := map[string]any{"cve": strings.ToLower(cve), "title": "minimatch ovunque", "upstream_service": "ui-lib", "upstream_version": "2.0.1",
		"recipe": map[string]any{"package": "minimatch", "safe_version": "3.1.2", "strategy": "parent", "notes": "Aggiornare glob, che porta minimatch corretta."}}
	lettore.do("POST", V+"/campaigns", camp, http.StatusForbidden)
	lead.do("POST", V+"/campaigns", camp, http.StatusForbidden)
	if r := sic.do("POST", V+"/campaigns", camp, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.recipe_parent" {
		t.Fatalf("ricetta senza padre: %s", jsonString(r))
	}
	if r := sic.do("POST", V+"/campaigns", map[string]any{"cve": "CVE-2000-0001"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.campaign_no_targets" {
		t.Fatalf("campagna senza bersagli: %s", jsonString(r))
	}
	obj(camp["recipe"])["parent"] = "glob"
	c := sic.do("POST", V+"/campaigns", camp, http.StatusCreated)
	if c["code"] != "CMP-1" || c["cve"] != cve || c["severity"] != "critical" || obj(c["recipe"])["code"] != "RC-1" || c["owner_id"] != sic.member {
		t.Fatalf("campagna aperta: %s", jsonString(c))
	}
	if due, _ := time.Parse(time.RFC3339, c["due_at"].(string)); !due.Equal(now().Add(48 * time.Hour)) {
		t.Fatalf("scadenza dall'orologio delle 48 ore: %v", c["due_at"])
	}
	states := func(c map[string]any) map[string]string {
		out := map[string]string{}
		for _, x := range list(c["targets"]) {
			out[obj(x)["service"].(string)] = obj(x)["state"].(string)
		}
		return out
	}
	target := func(c map[string]any, name string) map[string]any {
		for _, x := range list(c["targets"]) {
			if obj(x)["service"] == name {
				return obj(x)
			}
		}
		t.Fatalf("bersaglio %s mancante: %s", name, jsonString(c["targets"]))
		return nil
	}
	want := map[string]string{"orders-api": "ready", "billing": "released", "web-shop": "waiting_upstream", "ui-lib": "todo", "batch": "not_affected"}
	if got := states(c); jsonString(got) != jsonString(want) {
		t.Fatalf("stati dei bersagli: %v", got)
	}
	// Il bersaglio da fare porta la vulnerabilità da cui avviare «Prepara la correzione»;
	// quello non toccato dalla CVE no.
	if target(c, "ui-lib")["finding_id"] == nil || target(c, "batch")["finding_id"] != nil {
		t.Fatalf("vulnerabilità da preparare: %s", jsonString(c["targets"]))
	}
	sm := obj(c["summary"])
	if num(sm["total"]) != 5 || num(sm["done"]) != 2 || num(sm["percent"]) != 40 || num(sm["worse"]) != 1 || sm["complete"] != false {
		t.Fatalf("riepilogo: %s", jsonString(sm))
	}
	if f := obj(target(c, "orders-api")["fix"]); f["worse"] != true || f["strategy"] != "override" || f["pending"] != true || f["verdict"] != "red" {
		t.Fatalf("correzione peggiore della ricetta (il verdetto resta quello del passo 3): %s", jsonString(f))
	}
	if up := obj(c["upstream"]); up["service"] != "ui-lib" || up["released"] != false || num(up["dependents"]) != 1 || target(c, "web-shop")["uses_upstream"] != true {
		t.Fatalf("monte: %s", jsonString(c["upstream"]))
	}
	// Il team vede la campagna; agisce solo sulle sue applicazioni.
	lc := lead.do("GET", V+"/campaigns/cmp-1", nil, http.StatusOK)
	if lc["can_manage"] != false || target(lc, "orders-api")["can_act"] != true || target(lc, "web-shop")["can_act"] != false {
		t.Fatalf("campagna vista dal referente: %s", jsonString(lc))
	}
	lettore.do("POST", V+"/campaigns/CMP-1/close", map[string]any{"note": "x"}, http.StatusForbidden)
	lead.do("POST", V+"/campaigns/CMP-1/close", map[string]any{"note": "x"}, http.StatusForbidden)
	// Campagne e ricette sono di chi legge le vulnerabilità: il Lettore no (lettura per modulo).
	lettore.do("GET", V+"/campaigns?cve="+cve, nil, http.StatusForbidden)
	lettore.do("GET", V+"/recipes?package=MINIMATCH", nil, http.StatusForbidden)
	if l := list(lead.do("GET", V+"/campaigns?cve="+cve, nil, http.StatusOK)["items"]); len(l) != 1 || num(obj(obj(l[0])["summary"])["total"]) != 5 {
		t.Fatalf("elenco delle campagne: %s", jsonString(l))
	}
	if r := list(lead.do("GET", V+"/recipes?package=MINIMATCH", nil, http.StatusOK)["items"]); len(r) != 1 || num(obj(r[0])["campaigns"]) != 1 {
		t.Fatalf("ricette del pacchetto: %s", jsonString(r))
	}

	// --- Il monte rilascia la 2.0.1: chi lo usa passa a «da fare».
	release(uilib, "2.0.1")
	c = sic.do("GET", V+"/campaigns/CMP-1", nil, http.StatusOK)
	if target(c, "web-shop")["state"] != "todo" || obj(c["upstream"])["released"] != true {
		t.Fatalf("dopo il rilascio del monte: %v %s", states(c), jsonString(c["upstream"]))
	}
	report(uilib, "2.0.1")
	if c = sic.do("GET", V+"/campaigns/CMP-1", nil, http.StatusOK); target(c, "ui-lib")["state"] != "released" {
		t.Fatalf("monte rilasciato e verificato: %v", states(c))
	}

	// --- Scadenza passata: chi non ha chiuso è in ritardo (e si vede ancora a che punto è).
	clock.Add(3 * 24 * 3600)
	c = sic.do("GET", V+"/campaigns/CMP-1", nil, http.StatusOK)
	if w := target(c, "web-shop"); w["state"] != "late" || w["phase"] != "todo" || target(c, "orders-api")["phase"] != "ready" ||
		num(obj(c["summary"])["late"]) != 2 || c["overdue"] != true {
		t.Fatalf("bersagli in ritardo: %s", jsonString(c["targets"]))
	}
	if r := sic.do("POST", V+"/campaigns/CMP-1/close", map[string]any{}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.campaign_close_note" {
		t.Fatalf("chiusura senza nota con bersagli aperti: %s", jsonString(r))
	}
	if r := sic.do("POST", V+"/campaigns/CMP-1/close", map[string]any{"note": "Gli ultimi due passano nella campagna di gennaio"}, http.StatusOK); r["status"] != "closed" {
		t.Fatalf("campagna chiusa: %s", jsonString(r))
	}
	if l := list(sic.do("GET", V+"/campaigns", nil, http.StatusOK)["items"]); len(l) != 0 {
		t.Fatalf("aperte dopo la chiusura: %s", jsonString(l))
	}
	if l := list(sic.do("GET", V+"/campaigns?status=closed", nil, http.StatusOK)["items"]); len(l) != 1 {
		t.Fatalf("chiuse: %s", jsonString(l))
	}

	// --- Politica di Renovate: predefinita prudente; la cambia solo chi fa sicurezza; mai automerge sulle critiche.
	pol := lettore.do("GET", V+"/config/renovate-policy", nil, http.StatusOK)
	policy := obj(pol["policy"])
	if pol["default"] != true || pol["can_configure"] != false || obj(obj(policy["classes"])["critical"])["automerge"] != "none" || policy["block_overrides"] != true {
		t.Fatalf("politica predefinita: %s", jsonString(pol))
	}
	lead.do("PUT", V+"/config/renovate-policy", policy, http.StatusForbidden)
	obj(obj(policy["classes"])["critical"])["automerge"] = "patch"
	if r := sic.do("PUT", V+"/config/renovate-policy", policy, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.renovate_automerge_critical" {
		t.Fatalf("automerge sulle critiche: %s", jsonString(r))
	}
	obj(obj(policy["classes"])["critical"])["automerge"] = "none"
	obj(obj(policy["classes"])["high"])["min_release_age_days"] = 21
	if r := sic.do("PUT", V+"/config/renovate-policy", policy, http.StatusOK); r["default"] != false {
		t.Fatalf("politica salvata: %s", jsonString(r))
	}

	// --- Configurazione generata: deterministica, con il blocco del pacchetto in correzione.
	cfg := bearerDo(t, srv.URL, pipeTok, "GET", "/api/v1/devsecops/renovate-config?repository=SHOP/orders-api", nil, http.StatusOK)
	file := bearerDo(t, srv.URL, pipeTok, "GET", "/api/v1/devsecops/renovate-config?service=orders-api&format=file", nil, http.StatusOK)
	if jsonString(cfg["config"]) != jsonString(file) || cfg["criticality"] != "high" || file["minimumReleaseAge"] != "21 days" || file["internalChecksFilter"] != "strict" {
		t.Fatalf("configurazione di orders-api: %s", jsonString(cfg))
	}
	rules := jsonString(file["packageRules"])
	if !strings.Contains(rules, `"enabled":false,"matchPackageNames":["minimatch"]`) || !strings.Contains(rules, `"pnpm.overrides"`) || strings.Contains(rules, `"automerge":true`) {
		t.Fatalf("regole di orders-api: %s", rules)
	}
	again := sic.do("GET", "/api/v1/devsecops/renovate/services/orders-api", nil, http.StatusOK)
	if again["content"] != dsoContent(t, srv.URL, pipeTok) || again["can_propose"] != true || again["pull_request_repository"] != nil {
		t.Fatalf("stessi byte a ogni lettura: %s", jsonString(again))
	}
	low := bearerDo(t, srv.URL, pipeTok, "GET", "/api/v1/devsecops/renovate-config?service=web-shop&format=file", nil, http.StatusOK)
	if low["minimumReleaseAge"] != "3 days" || !strings.Contains(jsonString(low["packageRules"]), `"automerge":true`) || strings.Contains(jsonString(low["packageRules"]), "minimatch") {
		t.Fatalf("configurazione di un'applicazione bassa: %s", jsonString(low))
	}

	// --- Aggiornamenti in attesa dal CI, con il renovate.json del repository.
	current := `{"extends":["config:recommended"],"automerge":true,"packageRules":[]}`
	upd := func(refs ...string) map[string]any {
		all := map[string]any{
			"renovate/minimatch-3.x": map[string]any{"ref": "renovate/minimatch-3.x", "title": "Update dependency minimatch to v3.1.2", "update_type": "minor",
				"opened_at": now().Add(-72 * time.Hour).Format(time.RFC3339), "packages": []any{map[string]any{"name": "minimatch", "from": "3.0.4", "to": "3.1.2"}}},
			"renovate/express-override": map[string]any{"ref": "renovate/express-override", "update_type": "patch",
				"packages": []any{map[string]any{"name": "express", "from": "4.19.2", "to": "4.19.3", "dep_type": "overrides"}}},
			"renovate/react-18.x": map[string]any{"ref": "renovate/react-18.x", "update_type": "patch", "packages": []any{map[string]any{"name": "react", "from": "18.3.0", "to": "18.3.1"}}},
		}
		var ups []any
		for _, r := range refs {
			ups = append(ups, all[r])
		}
		return map[string]any{"service": orders, "engine": "renovate", "config": map[string]any{"path": "renovate.json", "content": current}, "updates": ups}
	}
	lead.do("POST", "/api/v1/devsecops/dependency-updates", upd(), http.StatusForbidden)
	push("dependency-updates", upd("renovate/minimatch-3.x", "renovate/express-override", "renovate/react-18.x"), http.StatusAccepted)
	risky := list(lettore.do("GET", "/api/v1/devsecops/dependency-updates?application="+keys["ORD"]+"&risky=1", nil, http.StatusOK)["items"])
	if len(risky) != 2 || obj(risky[0])["risk"] != "locked" || num(obj(risky[0])["days"]) != 3 || obj(risky[1])["risk"] != "override" ||
		!strings.HasPrefix(obj(list(obj(risky[0])["locked"])[0])["fix"].(string), "FX-") {
		t.Fatalf("aggiornamenti da guardare: %s", jsonString(risky))
	}
	view := sic.do("GET", "/api/v1/devsecops/renovate/services/orders-api", nil, http.StatusOK)
	cmp := obj(view["comparison"])
	if cmp["status"] != "different" || jsonString(cmp["missing_locks"]) != `["minimatch"]` || cmp["overrides_allowed"] != true || len(list(view["updates"])) != 3 {
		t.Fatalf("confronto con il file del repository: %s", jsonString(view))
	}
	// Un nuovo invio senza un aggiornamento lo chiude.
	push("dependency-updates", upd("renovate/minimatch-3.x", "renovate/react-18.x"), http.StatusAccepted)
	if l := list(sic.do("GET", "/api/v1/devsecops/dependency-updates?service=orders-api", nil, http.StatusOK)["items"]); len(l) != 2 {
		t.Fatalf("aggiornamenti dopo il secondo invio: %s", jsonString(l))
	}
	// Senza connettore la pull request non si apre: si copia il file. Il lettore non propone.
	lettore.do("POST", "/api/v1/devsecops/renovate/services/orders-api/propose", nil, http.StatusForbidden)
	if r := sic.do("POST", "/api/v1/devsecops/renovate/services/orders-api/propose", nil, http.StatusConflict); r["code"] != "renovate.no_connector" {
		t.Fatalf("proposta senza connettore: %s", jsonString(r))
	}

	// --- Registro.
	var audits int
	if err := d.Owner.QueryRow(ctx, `select count(distinct action) from audit_log where tenant_id = $1 and action in
		('devsecops.campaign_open', 'devsecops.campaign_close', 'devsecops.recipe_save', 'devsecops.renovate_policy', 'devsecops.dependency_updates')`, ten.TenantID).Scan(&audits); err != nil || audits != 5 {
		t.Fatalf("registro: %d %v", audits, err)
	}
}

// dsoContent legge il renovate.json di orders-api come testo, come lo scarica il CI.
func dsoContent(t *testing.T, base, token string) string {
	t.Helper()
	req, _ := http.NewRequest("GET", base+"/api/v1/devsecops/renovate-config?service=orders-api&format=file", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
