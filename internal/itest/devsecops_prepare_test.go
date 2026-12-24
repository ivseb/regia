//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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

// «Prepara le vulnerabilità»: il giudizio sui collegamenti è lo stesso della pagina «Collegamenti» e i passi, facoltativi,
// non lo cambiano. La lista dei passi per applicazione cambia man mano che si fanno
// i passi (repository collegato, SBOM e scansione al rilascio, scansione periodica, azioni
// consentite approvate, Renovate allineato); chi legge la vede ma non ha i collegamenti verso la
// configurazione; il filtro per team restringe l'elenco.
func TestDevsecopsPrepare(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "prep-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	email := func(n string) string { return n + "@" + slug + ".test" }
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Prepara", AdminEmail: email("admin"), AdminPassword: testPassword, Provision: provision})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range [][2]string{{"lead", "editor"}, {"lettore", "viewer"}, {"sic", "security_ops"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: email(m[0]), Name: m[0], Password: testPassword, Roles: []string{m[1]}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	work.Register(eng)
	rk := risk.Register(eng, ap)
	dso := devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	u := func(name string) *user { return login(t, srv.URL, email(name), testPassword) }
	admin, lead, lettore, sic := u("admin"), u("lead"), u("lettore"), u("sic")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	const P = "/api/v1/devsecops/vuln/prepare"

	// --- Catalogo: ORD (team Ordini) con un servizio sul repository, PAG (team Pagamenti) con un
	// servizio senza repository, VUO senza servizi (non compare).
	ordini := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": lead.member}, http.StatusCreated)["id"].(string)
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Pagamenti"}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;Ordini;Commercio elettronico\n" +
		"PAG;Pagamenti;alta;no;pubblici;Pagamenti;Commercio elettronico\n" +
		"VUO;Senza servizi;bassa;no;pubblici;Ordini;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any, want int) map[string]any {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		return bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/"+path, body, want)
	}
	orders := map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}
	push("services", map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}, http.StatusAccepted)
	push("services", map[string]any{"name": "payments-api", "application": "PAG"}, http.StatusAccepted)

	// get legge la pagina e restituisce le applicazioni per codice del nome.
	get := func(who *user, query string) (map[string]any, map[string]map[string]any) {
		t.Helper()
		v := who.do("GET", P+query, nil, http.StatusOK)
		apps := map[string]map[string]any{}
		for _, a := range list(v["items"]) {
			apps[obj(a)["application"].(string)] = obj(a)
		}
		return v, apps
	}
	// step dà stato e motivo di un passo dell'applicazione.
	step := func(app map[string]any, key string) string {
		for _, s := range list(app["steps"]) {
			if obj(s)["key"] == key {
				return obj(s)["state"].(string) + "/" + obj(s)["reason"].(string)
			}
		}
		return ""
	}
	want := func(who *user, key, expect string) map[string]any {
		t.Helper()
		_, apps := get(who, "")
		a := apps["Gestione ordini"]
		if got := step(a, key); got != expect {
			t.Fatalf("passo %s: %s invece di %s\n%s", key, got, expect, jsonString(a))
		}
		return a
	}

	// verdict è il giudizio sul collegamento con i suoi motivi; agrees controlla che la pagina «Collegamenti» dica lo
	// stesso di ogni applicazione e conti gli stessi numeri.
	verdict := func(app map[string]any) string {
		out := app["state"].(string)
		for _, w := range list(app["why"]) {
			out += "/" + obj(w)["code"].(string)
		}
		return out
	}
	agrees := func(when string) {
		t.Helper()
		v, apps := get(lettore, "")
		n := map[string]int{}
		for _, x := range list(lettore.do("GET", connectionsPath, nil, http.StatusOK)["applications"]) {
			a := obj(x)
			n[a["state"].(string)]++
			if p := apps[a["title"].(string)]; p != nil && p["state"] != a["state"] {
				t.Errorf("%s: %s è %v in Prepara e %v in Collegamenti", when, a["title"], p["state"], a["state"])
			}
		}
		sum := obj(v["summary"])
		if num(sum["receiving"]) != n["all"] || num(sum["part"]) != n["part"] || num(sum["stopped"]) != n["stopped"] || num(sum["never"]) != n["never"] ||
			num(sum["applications"]) != n["all"]+n["part"]+n["stopped"]+n["never"] {
			t.Errorf("%s: Prepara conta %s, Collegamenti %v", when, jsonString(sum), n)
		}
	}

	// --- Niente ancora: due applicazioni elencate (VUO non ha servizi, ma si conta), nessuna collegata.
	v, apps := get(lettore, "")
	if len(apps) != 2 || apps["Senza servizi"] != nil || num(obj(v["summary"])["applications"]) != 3 || num(obj(v["summary"])["never"]) != 3 || num(obj(v["summary"])["silent"]) != 1 {
		t.Fatalf("elenco iniziale: %s", jsonString(v))
	}
	ord := apps["Gestione ordini"]
	if verdict(ord) != "never/never" || step(ord, "connected") != "todo/no_integration" ||
		step(ord, "release_scan") != "todo/pipeline_missing" || step(ord, "weekly_scan") != "todo/no_scan" ||
		step(ord, "actions") != "todo/none" || step(ord, "renovate") != "todo/unknown" {
		t.Fatalf("passi iniziali: %s", jsonString(ord))
	}
	if pag := apps["Pagamenti"]; step(pag, "actions") != "na/needs_repository" || step(pag, "renovate") != "na/needs_repository" {
		t.Fatalf("servizio senza repository: %s", jsonString(pag))
	}
	agrees("all'inizio")
	// Permessi: il lettore vede, senza i collegamenti alla configurazione; l'amministratore li ha.
	if v["can_connect"] != false || v["can_policy"] != false || v["can_actions"] != false || v["can_token"] != false {
		t.Fatalf("permessi del lettore: %s", jsonString(v))
	}
	if a := admin.do("GET", P, nil, http.StatusOK); a["can_connect"] != true || a["can_policy"] != true || a["can_actions"] != true || a["can_token"] != true {
		t.Fatalf("permessi dell'amministratore: %s", jsonString(a))
	}
	if s := sic.do("GET", P, nil, http.StatusOK); s["can_actions"] != true || s["can_connect"] != false {
		t.Fatalf("permessi della sicurezza: %s", jsonString(s))
	}
	// Filtro per team.
	if v, f := get(lettore, "?team="+ordini); len(f) != 1 || f["Gestione ordini"] == nil || num(obj(v["summary"])["applications"]) != 2 {
		t.Fatalf("filtro per team: %v", f)
	}

	// --- 1. Un'integrazione GitHub con un profilo che legge SBOM e scansione dagli allegati; il
	// repository prima proposto, poi confermato.
	var integID, profID string
	if err := d.Owner.QueryRow(ctx, `insert into pipeline_profiles (tenant_id, id, key, name) values ($1, gen_random_uuid(), 'rilasci', 'Rilasci') returning id::text`,
		ten.TenantID).Scan(&profID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `insert into pipeline_profile_versions (tenant_id, profile_id, version, definition) values ($1, $2, 1, $3)`, ten.TenantID, profID,
		`{"format":"regia.profile/v1","release":{"sbom":{"asset":"sbom.cdx.json"},"vulnerabilities":{"asset":"vulns.json"}}}`); err != nil {
		t.Fatal(err)
	}
	if err := d.Owner.QueryRow(ctx, `insert into integrations (tenant_id, kind, name, config) values ($1, 'github', 'GitHub', jsonb_build_object('profile_id', $2::text)) returning id::text`,
		ten.TenantID, profID).Scan(&integID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `insert into connector_repositories (tenant_id, id, integration_id, external_id, full_name, name, service_name, mapping_status)
		values ($1, gen_random_uuid(), $2, '1', 'shop/orders-api', 'orders-api', 'orders-api', 'suggested')`, ten.TenantID, integID); err != nil {
		t.Fatal(err)
	}
	want(lettore, "connected", "todo/not_confirmed")
	if _, err := d.Owner.Exec(ctx, `update connector_repositories set mapping_status = 'confirmed' where tenant_id = $1`, ten.TenantID); err != nil {
		t.Fatal(err)
	}
	a := want(lettore, "connected", "done/confirmed")
	facts := obj(obj(list(a["services"])[0])["facts"])
	if step(a, "release_scan") != "todo/profile_ready" || facts["integration_kind"] != "github" || facts["profile"] != "Rilasci" {
		t.Fatalf("dopo il collegamento: %s", jsonString(a))
	}
	if _, f := get(lettore, ""); step(f["Pagamenti"], "connected") != "todo/not_found" {
		t.Fatalf("servizio non visto dal connettore: %s", jsonString(f["Pagamenti"]))
	}

	// --- 2. Il rilascio con SBOM e scansione: la scansione del rilascio non è quella periodica.
	now := time.Now().UTC()
	rel := now.Add(-72 * time.Hour)
	push("releases", map[string]any{"service": orders, "version": "1.0.0", "environment": "prod", "at": rel.Format(time.RFC3339)}, http.StatusAccepted)
	push("sboms", map[string]any{"service": orders, "version": "1.0.0", "document": map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.5",
		"components": []any{map[string]any{"type": "library", "name": "lodash", "version": "4.17.20", "purl": "pkg:npm/lodash@4.17.20"}}}}, http.StatusAccepted)
	report := func(at time.Time) {
		t.Helper()
		push("vuln-reports", map[string]any{"service": orders, "version": "1.0.0", "scanner": "grype", "scanned_at": at.Format(time.RFC3339),
			"vulnerabilities": []any{map[string]any{"id": "CVE-2026-61001", "severity": "high", "package": "lodash", "version": "4.17.20", "layer": "app"}}}, http.StatusAccepted)
	}
	report(rel.Add(time.Hour))
	want(lettore, "release_scan", "done/received")
	// I dati arrivano, ma non si sa dove gira: una parte manca, e non è un passo facoltativo.
	if a = want(lettore, "weekly_scan", "todo/never"); verdict(a) != "part/where_unknown" {
		t.Fatalf("giudizio dopo il rilascio: %s", jsonString(a))
	}
	agrees("senza sapere dove gira")
	if _, err := d.Owner.Exec(ctx, `with p as (insert into platforms (tenant_id, name, kind) values ($1, 'Server di prova', 'vm') returning id)
		update installations set exposure = 'internal', platform_id = p.id from p where tenant_id = $1`, ten.TenantID); err != nil {
		t.Fatal(err)
	}
	// Con vulnerabilità, rilasci e luogo è a posto, anche se tre passi facoltativi non sono fatti.
	if a = want(lettore, "weekly_scan", "todo/never"); verdict(a) != "all" {
		t.Fatalf("giudizio con tutti i dati: %s", jsonString(a))
	}
	agrees("con tutti i dati")

	// --- 3. Scansione periodica: una di 20 giorni fa (fatta giorni dopo il suo rilascio, quindi
	// periodica, ma vecchia), poi una di oggi.
	push("releases", map[string]any{"service": orders, "version": "0.9.0", "environment": "prod", "at": now.Add(-30 * 24 * time.Hour).Format(time.RFC3339)}, http.StatusAccepted)
	push("vuln-reports", map[string]any{"service": orders, "version": "0.9.0", "scanner": "grype", "scanned_at": now.Add(-20 * 24 * time.Hour).Format(time.RFC3339),
		"vulnerabilities": []any{}}, http.StatusAccepted)
	want(lettore, "weekly_scan", "todo/stale")
	report(now.Add(-time.Hour))
	want(lettore, "weekly_scan", "done/recent")

	// --- 4. Azioni consentite: senza credenziale solo lettura, poi da approvare, poi pronte.
	const O = "/api/v1/devsecops/ops"
	rescan := sic.do("POST", O+"/catalog", map[string]any{"kind": "rescan", "name": "Rilancia l'analisi", "engine": "simulated", "workflow": "regia-rescan.yml", "ref": "main"}, http.StatusCreated)["id"].(string)
	fix := sic.do("POST", O+"/catalog", map[string]any{"kind": "prepare_fix", "name": "Prepara la correzione", "engine": "simulated", "workflow": "regia-fix.yml", "ref": "main"}, http.StatusCreated)["id"].(string)
	want(lettore, "actions", "todo/read_only")
	for _, id := range []string{rescan, fix} {
		sic.do("PATCH", O+"/catalog/"+id, map[string]any{"trigger_token": "token-di-avvio-solo-per-la-prova"}, http.StatusOK)
	}
	want(lettore, "actions", "todo/unapproved")
	for _, id := range []string{rescan, fix} {
		files := list(sic.do("POST", O+"/catalog/"+id+"/check", nil, http.StatusOK)["files"])
		sic.do("POST", O+"/catalog/"+id+"/approve", map[string]any{"sha": obj(files[0])["sha"]}, http.StatusOK)
	}
	a = want(lettore, "actions", "done/ready")
	if facts := obj(obj(list(a["services"])[0])["facts"]); facts["rescan"] != "ready" || facts["prepare_fix"] != "ready" {
		t.Fatalf("azioni pronte: %s", jsonString(a))
	}

	// --- 5. Renovate: letto senza file (con le pull request di Dependabot), poi il file del
	// repository diverso, poi quello generato da Regia.
	if _, err := d.Owner.Exec(ctx, `insert into renovate_repo_configs (tenant_id, service_id, content, source, read_at, found)
		select tenant_id, id, '', 'connector', now(), false from services where tenant_id = $1 and name = 'orders-api'`, ten.TenantID); err != nil {
		t.Fatal(err)
	}
	a = want(lettore, "renovate", "todo/missing")
	if facts := obj(obj(list(a["services"])[0])["facts"]); facts["renovate"] != "missing" || facts["renovate_read_at"] == nil || facts["dependabot"] != false {
		t.Fatalf("letto senza file: %s", jsonString(facts))
	}
	push("dependency-updates", map[string]any{"service": orders, "engine": "dependabot", "updates": []any{map[string]any{"ref": "dependabot/npm_and_yarn/lodash-4.17.21",
		"title": "Bump lodash from 4.17.20 to 4.17.21", "update_type": "patch", "packages": []any{map[string]any{"name": "lodash", "from": "4.17.20", "to": "4.17.21"}}}}}, http.StatusAccepted)
	if a = want(lettore, "renovate", "todo/missing"); obj(obj(list(a["services"])[0])["facts"])["dependabot"] != true {
		t.Fatalf("pull request di Dependabot: %s", jsonString(a))
	}
	upd := func(content string) map[string]any {
		return map[string]any{"service": orders, "engine": "renovate", "config": map[string]any{"path": "renovate.json", "content": content}, "updates": []any{}}
	}
	push("dependency-updates", upd(`{"extends":["config:recommended"],"automerge":true}`), http.StatusAccepted)
	want(lettore, "renovate", "todo/different")
	file := bearerDo(t, srv.URL, pipeTok, "GET", "/api/v1/devsecops/renovate-config?service=orders-api&format=file", nil, http.StatusOK)
	push("dependency-updates", upd(jsonString(file)), http.StatusAccepted)
	want(lettore, "renovate", "done/aligned")
	agrees("alla fine")
}
