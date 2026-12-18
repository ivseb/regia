//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/devtools/fakegithub"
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

// DevSecOps: operazioni idempotenti fuori produzione. Regia avvia nel CI solo le
// azioni del catalogo, con il file del workflow approvato dalla sicurezza e una credenziale di
// avvio separata; la produzione passa solo dal cancello di rilascio. Qui con il motore
// simulato (attivo solo in sviluppo): idempotenza, limiti, produzione respinta, file cambiato,
// credenziale assente, permessi (team, altro team, sicurezza, fornitore dentro e fuori dal
// perimetro), stato dal CI, collegamento con il resoconto della correzione, registro.
func TestDevsecopsOperazioni(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "ops-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	email := func(n string) string { return n + "@" + slug + ".test" }
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Operazioni", AdminEmail: email("admin"), AdminPassword: testPassword, Provision: provision})
	if err != nil {
		t.Fatal(err)
	}
	add := func(name, typ string, roles ...string) string {
		id, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: email(name), Name: name, Password: testPassword, Roles: roles, MemberType: typ})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	add("lead", "", "editor")
	add("altro", "", "editor")
	add("lettore", "", "viewer")
	add("sic", "", "security_ops")
	paoloID := add("paolo", "supplier")

	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	work.Register(eng)
	rk := risk.Register(eng, ap)
	dso := devsecops.Register(eng, nil)
	var clock atomic.Int64
	clock.Store(time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC).Unix())
	now := func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	advance := func(d time.Duration) { clock.Add(int64(d / time.Second)) }
	dso.Now, rk.Now = now, now
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	u := func(name string) *user { return login(t, srv.URL, email(name), testPassword) }
	admin, lead, altro, lettore, sic := u("admin"), u("lead"), u("altro"), u("lettore"), u("sic")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	const O = "/api/v1/devsecops/ops"
	wantCode := func(r map[string]any, code string) {
		t.Helper()
		if r["code"] != "validation.devsecops."+code {
			t.Fatalf("atteso %s: %s", code, jsonString(r))
		}
	}

	// --- Catalogo: ORD del team Ordini (guidato da lead), PAG del team Pagamenti (guidato da altro).
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": lead.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Pagamenti", "lead_id": altro.member}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;Ordini;Commercio elettronico\n" +
		"PAG;Pagamenti;alta;no;pubblici;Pagamenti;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	appKey := map[string]string{}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		appKey[obj(a)["code"].(string)] = obj(a)["key"].(string)
	}
	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any, want int) map[string]any {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		return bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/"+path, body, want)
	}
	orders := map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}
	payments := map[string]any{"name": "payments-api", "repository": "shop/payments-api", "application": "PAG"}
	push("releases", map[string]any{"service": orders, "version": "1.0.0", "environment": "staging", "at": "2026-11-30T09:00:00Z"}, http.StatusAccepted)
	push("releases", map[string]any{"service": orders, "version": "1.0.0", "environment": "prod", "at": "2026-11-30T10:00:00Z"}, http.StatusAccepted)
	push("releases", map[string]any{"service": payments, "version": "2.0.0", "environment": "staging", "at": "2026-11-30T09:00:00Z"}, http.StatusAccepted)
	const cveA, cveB, cveC = "CVE-2026-60001", "CVE-2026-60002", "CVE-2026-60003"
	vuln := func(id, sev, pkg string) map[string]any {
		return map[string]any{"id": id, "severity": sev, "package": pkg, "version": "1.0.0", "layer": "app"}
	}
	push("vuln-reports", map[string]any{"service": orders, "version": "1.0.0", "scanner": "grype", "scanned_at": now().Format(time.RFC3339),
		"vulnerabilities": []any{vuln(cveA, "critical", "lodash"), vuln(cveB, "high", "express")}}, http.StatusAccepted)
	push("vuln-reports", map[string]any{"service": payments, "version": "2.0.0", "scanner": "grype", "scanned_at": now().Format(time.RFC3339),
		"vulnerabilities": []any{vuln(cveC, "high", "axios")}}, http.StatusAccepted)
	finding := map[string]string{}
	where := map[string]string{}
	for _, it := range list(admin.do("GET", "/api/v1/devsecops/vuln/items?stage=all&limit=50", nil, http.StatusOK)["items"]) {
		finding[obj(it)["cve"].(string)] = obj(it)["id"].(string)
		var ws []string
		for _, w := range list(obj(it)["where"]) {
			ws = append(ws, obj(w)["environment"].(string)+" "+obj(w)["version"].(string))
		}
		where[obj(it)["cve"].(string)] = strings.Join(ws, ", ")
	}
	// Dove gira: gli ambienti in cui gira una versione che la contiene, in ordine (staging prima di prod).
	if where[cveA] != "staging 1.0.0, prod 1.0.0" || where[cveC] != "staging 2.0.0" {
		t.Fatalf("dove gira: %v", where)
	}
	if len(finding) != 3 {
		t.Fatalf("vulnerabilità di partenza: %v", finding)
	}
	rescanOrders := map[string]any{"kind": "rescan", "service": "orders-api"}

	// --- Nessuna azione nel catalogo: niente da avviare.
	wantCode(lead.do("POST", O+"/requests", rescanOrders, http.StatusUnprocessableEntity), "ops_no_action")
	if a := lead.do("GET", O+"/availability?kind=rescan&service=orders-api", nil, http.StatusOK); a["state"] != "none" {
		t.Fatalf("disponibilità senza azioni: %s", jsonString(a))
	}

	// --- Solo la sicurezza gestisce il catalogo; il file e il ramo vengono dalla configurazione.
	rescanIn := map[string]any{"kind": "rescan", "name": "Rilancia l'analisi", "engine": "simulated", "workflow": "regia-rescan.yml", "ref": "main"}
	lead.do("POST", O+"/catalog", rescanIn, http.StatusForbidden)
	bad := map[string]any{"kind": "rescan", "name": "Sbagliata", "engine": "simulated", "workflow": "script.sh", "ref": "main"}
	wantCode(sic.do("POST", O+"/catalog", bad, http.StatusUnprocessableEntity), "ops_workflow")
	bad["workflow"], bad["engine"] = "x.yml", "ftp"
	wantCode(sic.do("POST", O+"/catalog", bad, http.StatusUnprocessableEntity), "ops_engine")
	rescan := sic.do("POST", O+"/catalog", rescanIn, http.StatusCreated)
	rescanID := rescan["id"].(string)
	if rescan["trigger_set"] != false || rescan["engine"] != "simulated" {
		t.Fatalf("azione appena creata: %s", jsonString(rescan))
	}

	// --- Credenziale di avvio assente: Regia qui può solo leggere.
	wantCode(lead.do("POST", O+"/requests", rescanOrders, http.StatusUnprocessableEntity), "ops_read_only")
	if a := lead.do("GET", O+"/availability?kind=rescan&service=orders-api", nil, http.StatusOK); a["state"] != "read_only" {
		t.Fatalf("disponibilità senza credenziale: %s", jsonString(a))
	}
	const segreto = "token-di-avvio-solo-per-la-prova"
	upd := sic.do("PATCH", O+"/catalog/"+rescanID, map[string]any{"trigger_token": segreto}, http.StatusOK)
	if upd["trigger_set"] != true || strings.Contains(jsonString(upd), segreto) {
		t.Fatalf("credenziale impostata (e mai restituita): %s", jsonString(upd))
	}
	cat := lead.do("GET", O+"/catalog", nil, http.StatusOK)
	if cat["can_manage"] != false || len(list(cat["items"])) != 1 || strings.Contains(jsonString(cat), segreto) {
		t.Fatalf("catalogo visto dal team: %s", jsonString(cat))
	}

	// --- File non ancora approvato; la verifica legge lo SHA su ogni servizio.
	wantCode(lead.do("POST", O+"/requests", rescanOrders, http.StatusUnprocessableEntity), "ops_not_approved")
	lead.do("POST", O+"/catalog/"+rescanID+"/check", nil, http.StatusForbidden)
	chk := sic.do("POST", O+"/catalog/"+rescanID+"/check", nil, http.StatusOK)
	files := list(chk["files"])
	if len(files) != 2 || obj(files[0])["sha"] == "" || obj(files[0])["approved"] != false || chk["state"] != "unapproved" {
		t.Fatalf("verifica dei file: %s", jsonString(chk))
	}
	sha1 := obj(files[0])["sha"].(string)
	lead.do("POST", O+"/catalog/"+rescanID+"/approve", map[string]any{"sha": sha1}, http.StatusForbidden)
	wantCode(sic.do("POST", O+"/catalog/"+rescanID+"/approve", map[string]any{"sha": "abc"}, http.StatusUnprocessableEntity), "ops_sha")
	if a := sic.do("POST", O+"/catalog/"+rescanID+"/approve", map[string]any{"sha": sha1, "note": "rivisto il workflow"}, http.StatusOK); a["state"] != "ready" {
		t.Fatalf("azione approvata: %s", jsonString(a))
	}

	// --- Permessi: chi legge no, l'altro team no; il team del servizio sì.
	lettore.do("POST", O+"/requests", rescanOrders, http.StatusForbidden)
	altro.do("POST", O+"/requests", rescanOrders, http.StatusForbidden)
	if a := altro.do("GET", O+"/availability?kind=rescan&service=orders-api", nil, http.StatusOK); a["state"] != "forbidden" {
		t.Fatalf("disponibilità per l'altro team: %s", jsonString(a))
	}
	op1 := lead.do("POST", O+"/requests", rescanOrders, http.StatusAccepted)
	if op1["code"] != "OP-1" || op1["status"] != "running" || op1["via"] != "team" || op1["sha"] != sha1 || op1["engine"] != "simulated" || op1["run_id"] != "sim-OP-1" {
		t.Fatalf("prima operazione: %s", jsonString(op1))
	}
	op1ID := op1["id"].(string)

	// --- Idempotenza: la stessa richiesta, anche da un'altra persona, restituisce quella in corso.
	if r := lead.do("POST", O+"/requests", rescanOrders, http.StatusOK); r["id"] != op1ID || r["deduplicated"] != true {
		t.Fatalf("richiesta ripetuta: %s", jsonString(r))
	}
	if r := sic.do("POST", O+"/requests", rescanOrders, http.StatusOK); r["id"] != op1ID {
		t.Fatalf("richiesta ripetuta dalla sicurezza: %s", jsonString(r))
	}
	if a := lead.do("GET", O+"/availability?kind=rescan&service=orders-api", nil, http.StatusOK); a["state"] != "ready" || obj(a["running"])["id"] != op1ID {
		t.Fatalf("disponibilità con un'operazione in corso: %s", jsonString(a))
	}
	// L'altro team avvia sul suo servizio; la sicurezza ovunque.
	if r := altro.do("POST", O+"/requests", map[string]any{"kind": "rescan", "service": "payments-api", "environment": "staging"}, http.StatusAccepted); r["via"] != "team" || r["environment"] != "staging" {
		t.Fatalf("operazione dell'altro team: %s", jsonString(r))
	}
	if r := sic.do("POST", O+"/requests", map[string]any{"kind": "rescan", "service": "payments-api"}, http.StatusAccepted); r["via"] != "security" {
		t.Fatalf("operazione della sicurezza: %s", jsonString(r))
	}

	// --- Produzione: respinta, e la richiesta resta nel registro.
	prod := lead.do("POST", O+"/requests", map[string]any{"kind": "rescan", "service": "orders-api", "environment": "prod"}, http.StatusUnprocessableEntity)
	wantCode(prod, "ops_production")
	prodCode, _ := obj(prod["params"])["operation"].(string)
	if p := admin.do("GET", O+"/requests/"+prodCode, nil, http.StatusOK); p["status"] != "rejected" || p["reason"] != "production" {
		t.Fatalf("richiesta verso la produzione: %s", jsonString(p))
	}

	// --- Stato dal CI: solo con il token della pipeline; uno stato finale non cambia più.
	lead.do("POST", O+"/requests/"+op1ID+"/status", map[string]any{"status": "succeeded"}, http.StatusForbidden)
	st := bearerDo(t, srv.URL, pipeTok, "POST", O+"/requests/"+op1ID+"/status", map[string]any{"status": "succeeded", "url": "https://ci.example.test/run/1"}, http.StatusOK)
	if st["status"] != "succeeded" || st["run_url"] != "https://ci.example.test/run/1" || st["finished_at"] == nil {
		t.Fatalf("stato dal CI: %s", jsonString(st))
	}
	wantCode(bearerDo(t, srv.URL, pipeTok, "POST", O+"/requests/OP-1/status", map[string]any{"status": "failed"}, http.StatusUnprocessableEntity), "ops_closed")
	// Riuscita da poco: entro la finestra si restituisce ancora; dopo, se ne apre una nuova.
	if r := lead.do("POST", O+"/requests", rescanOrders, http.StatusOK); r["id"] != op1ID {
		t.Fatalf("riuscita entro la finestra: %s", jsonString(r))
	}
	advance(31 * time.Minute)
	op2 := lead.do("POST", O+"/requests", rescanOrders, http.StatusAccepted)
	if op2["id"] == op1ID {
		t.Fatalf("dopo la finestra serve una richiesta nuova: %s", jsonString(op2))
	}
	bearerDo(t, srv.URL, pipeTok, "POST", O+"/requests/"+op2["id"].(string)+"/status", map[string]any{"status": "failed", "detail": "analisi interrotta"}, http.StatusOK)

	// --- Il file del workflow cambia (qui: la revisione dell'azione simulata): bloccata.
	sic.do("PATCH", O+"/catalog/"+rescanID, map[string]any{"revision": 2}, http.StatusOK)
	blocked := lead.do("POST", O+"/requests", rescanOrders, http.StatusUnprocessableEntity)
	wantCode(blocked, "ops_sha_changed")
	bCode, _ := obj(blocked["params"])["operation"].(string)
	if b := lead.do("GET", O+"/requests/"+bCode, nil, http.StatusOK); b["status"] != "blocked" || b["reason"] != "sha_changed" || b["sha"] == sha1 {
		t.Fatalf("operazione bloccata: %s", jsonString(b))
	}
	if a := lead.do("GET", O+"/availability?kind=rescan&service=orders-api", nil, http.StatusOK); a["state"] != "blocked" {
		t.Fatalf("disponibilità con il file cambiato: %s", jsonString(a))
	}
	chk = sic.do("POST", O+"/catalog/"+rescanID+"/check", nil, http.StatusOK)
	if chk["state"] != "blocked" || num(chk["blocked"]) != 2 {
		t.Fatalf("azione bloccata: %s", jsonString(chk))
	}
	sha2 := obj(list(chk["files"])[0])["sha"].(string)
	sic.do("POST", O+"/catalog/"+rescanID+"/approve", map[string]any{"sha": sha2}, http.StatusOK)
	sic.do("POST", O+"/catalog/"+rescanID+"/revoke", map[string]any{"sha": sha1}, http.StatusOK)

	// --- Prepara la correzione: un'azione a parte, approvata; il ramo atteso va al correttore.
	fixIn := map[string]any{"kind": "prepare_fix", "name": "Prepara la correzione", "engine": "simulated", "workflow": "regia-fix.yml", "ref": "main", "trigger_token": segreto}
	fixAct := sic.do("POST", O+"/catalog", fixIn, http.StatusCreated)
	chk = sic.do("POST", O+"/catalog/"+fixAct["id"].(string)+"/check", nil, http.StatusOK)
	sic.do("POST", O+"/catalog/"+fixAct["id"].(string)+"/approve", map[string]any{"sha": obj(list(chk["files"])[0])["sha"]}, http.StatusOK)
	lead.do("POST", O+"/requests", map[string]any{"kind": "prepare_fix"}, http.StatusUnprocessableEntity) // manca la vulnerabilità
	fx := lead.do("POST", O+"/requests", map[string]any{"kind": "prepare_fix", "finding": finding[cveA]}, http.StatusAccepted)
	if fx["cve"] != cveA || fx["package"] != "lodash" || fx["service"] != "orders-api" || !strings.HasPrefix(fx["expected_ref"].(string), "regia/op-") {
		t.Fatalf("preparazione della correzione: %s", jsonString(fx))
	}
	// Chiederla di nuovo mentre è in corso non ne avvia una seconda: si ritrova la stessa.
	if r := lead.do("POST", O+"/requests", map[string]any{"kind": "prepare_fix", "finding": finding[cveA]}, http.StatusOK); r["id"] != fx["id"] || r["deduplicated"] != true {
		t.Fatalf("seconda richiesta uguale: %s", jsonString(r))
	}
	// La pagina della CVE porta le richieste «Prepara la correzione» (e, dopo il resoconto, le correzioni).
	if r := lead.do("GET", "/api/v1/devsecops/vuln/cves/"+cveA, nil, http.StatusOK); len(list(r["operations"])) != 1 || obj(list(r["operations"])[0])["id"] != fx["id"] || len(list(r["fixes"])) != 0 {
		t.Fatalf("richieste nella CVE: %s", jsonString(r["operations"]))
	}
	// Il resoconto con quel ramo si collega alla richiesta e la chiude; il contratto non cambia.
	push("fix-attempts", map[string]any{"service": orders, "ref": fx["expected_ref"], "base_version": "1.0.0", "version": "1.0.1", "status": "ready", "engine": "correttore",
		"changes": []any{map[string]any{"package": "lodash", "from": "4.17.20", "to": "4.17.21", "strategy": "direct"}},
		"fixed":   []any{strings.ToLower(cveA)}}, http.StatusAccepted)
	if r := lead.do("GET", O+"/requests/"+fx["id"].(string), nil, http.StatusOK); r["status"] != "succeeded" || r["fix_code"] != "FX-1" {
		t.Fatalf("resoconto collegato: %s", jsonString(r))
	}
	if r := lead.do("GET", "/api/v1/devsecops/vuln/cves/"+cveA, nil, http.StatusOK); len(list(r["fixes"])) != 1 || obj(list(r["fixes"])[0])["code"] != "FX-1" {
		t.Fatalf("correzioni nella CVE: %s", jsonString(r["fixes"]))
	}

	// --- Limiti: per servizio e per organizzazione, solo la sicurezza li cambia.
	limits := func(svc, ten int) map[string]any {
		return map[string]any{"per_service_hour": svc, "per_tenant_hour": ten, "window_minutes": 30}
	}
	lead.do("PUT", O+"/settings", limits(2, 60), http.StatusForbidden)
	sic.do("PUT", O+"/settings", limits(0, 60), http.StatusUnprocessableEntity)
	sic.do("PUT", O+"/settings", limits(2, 60), http.StatusOK)
	rate := lead.do("POST", O+"/requests", rescanOrders, http.StatusUnprocessableEntity)
	wantCode(rate, "ops_rate_service")
	if num(obj(rate["params"])["max"]) != 2 {
		t.Fatalf("limite per servizio: %s", jsonString(rate))
	}
	sic.do("PUT", O+"/settings", limits(100, 3), http.StatusOK)
	rate = altro.do("POST", O+"/requests", map[string]any{"kind": "prepare_fix", "finding": finding[cveC]}, http.StatusUnprocessableEntity)
	wantCode(rate, "ops_rate_tenant")
	if num(obj(rate["params"])["max"]) != 3 {
		t.Fatalf("limite per organizzazione: %s", jsonString(rate))
	}
	if s := sic.do("PUT", O+"/settings", limits(6, 60), http.StatusOK); num(s["per_service_hour"]) != 6 {
		t.Fatalf("limiti ripristinati: %s", jsonString(s))
	}

	// --- Fornitore: solo sulle applicazioni affidate, dalle rotte del portale.
	sup := admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "Fornitore di prova"}, http.StatusCreated)
	if _, err := d.Owner.Exec(ctx, "insert into supplier_members (tenant_id, supplier_id, member_id) values ($1, $2, $3)", ten.TenantID, sup["id"], paoloID); err != nil {
		t.Fatal(err)
	}
	paolo := anonClient(t, srv.URL)
	paolo.do("POST", "/api/v1/auth/login", map[string]any{"email": email("paolo"), "password": testPassword}, http.StatusOK)
	setup := paolo.do("POST", "/api/v1/auth/mfa/setup", nil, http.StatusOK)
	paolo.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, http.StatusOK)
	paolo.member = paoloID
	const P = "/api/v1/supplier-portal/ops"
	supFix := func(cve string, want int) map[string]any {
		return paolo.do("POST", P+"/requests", map[string]any{"kind": "prepare_fix", "finding": finding[cve]}, want)
	}
	supFix(cveB, http.StatusNotFound) // nessuna applicazione affidata
	admin.do("POST", "/api/v1/suppliers/"+sup["id"].(string)+"/assignments", map[string]any{"application": appKey["ORD"],
		"ends_on": time.Now().AddDate(0, 0, 90).Format(time.DateOnly)}, http.StatusCreated)
	if r := supFix(cveB, http.StatusAccepted); r["via"] != "supplier" || r["cve"] != cveB {
		t.Fatalf("operazione del fornitore: %s", jsonString(r))
	}
	supFix(cveC, http.StatusNotFound) // PAG non è affidata
	paolo.do("POST", P+"/requests", map[string]any{"kind": "rescan", "service": "payments-api"}, http.StatusNotFound)
	if a := paolo.do("GET", P+"/availability?kind=rescan&service=orders-api", nil, http.StatusOK); a["state"] != "ready" {
		t.Fatalf("disponibilità per il fornitore: %s", jsonString(a))
	}
	paolo.do("GET", P+"/availability?kind=rescan&service=payments-api", nil, http.StatusNotFound)
	for _, path := range []string{O + "/requests", O + "/catalog"} {
		if status, code := rawCall(t, paolo, "GET", path); status != http.StatusNotFound || code != "perimeter.outside" {
			t.Fatalf("%s per il fornitore: %d %s", path, status, code)
		}
	}
	pl := paolo.do("GET", P+"/requests", nil, http.StatusOK)
	for _, it := range list(pl["items"]) {
		if obj(it)["service"] != "orders-api" {
			t.Fatalf("il fornitore vede un'operazione fuori perimetro: %s", jsonString(it))
		}
	}
	if num(pl["total"]) == 0 {
		t.Fatalf("operazioni del fornitore: %s", jsonString(pl))
	}
	admin.do("GET", P+"/requests", nil, http.StatusForbidden) // il portale è per i fornitori

	// --- Registro: cronologia con filtri e conteggi; il registro di audit tiene ogni richiesta.
	all := lettore.do("GET", O+"/requests?limit=100", nil, http.StatusOK)
	c := obj(all["counts"])
	if num(all["total"]) != num(c["all"]) || num(c["succeeded"]) < 2 || num(c["failed"]) < 1 || num(c["stopped"]) < 4 || num(c["active"]) < 2 {
		t.Fatalf("cronologia: %s", jsonString(c))
	}
	for _, it := range list(lettore.do("GET", O+"/requests?status=stopped&limit=100", nil, http.StatusOK)["items"]) {
		if s := obj(it)["status"]; s != "rejected" && s != "blocked" {
			t.Fatalf("filtro delle fermate: %s", jsonString(it))
		}
	}
	if r := lettore.do("GET", O+"/requests?kind=prepare_fix&application="+appKey["ORD"], nil, http.StatusOK); num(r["total"]) != 2 {
		t.Fatalf("filtro per tipo e applicazione: %s", jsonString(r))
	}
	var audited int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'devsecops.ops_request'`, ten.TenantID).Scan(&audited); err != nil || audited < 8 {
		t.Fatalf("registro di audit delle operazioni: %d %v", audited, err)
	}
	if strings.Contains(jsonString(all), segreto) {
		t.Fatal("la credenziale di avvio compare nella cronologia")
	}
}

// Le operazioni con il motore GitHub, contro il finto GitHub: lo SHA del blob del workflow si
// legge con la credenziale di lettura dell'integrazione, l'avvio (workflow_dispatch) usa solo
// la credenziale di avvio, con il ramo del catalogo e gli input chiusi di Regia.
func TestDevsecopsOperazioniGitHub(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "opsgh-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Operazioni GitHub", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision}}); err != nil {
		t.Fatal(err)
	}
	const avvio = "token-di-avvio-del-finto-github"
	const wf = ".github/workflows/regia-rescan.yml"
	fg := fakegithub.New()
	fg.BasePath, fg.Enterprise = "/api/v3", "3.15.0"
	fg.AddRepo("esempio", "ordini-api")
	fg.SetFile("esempio/ordini-api", "main", wf, []byte("on: workflow_dispatch\n"))
	type dispatch struct {
		Path   string
		Ref    string            `json:"ref"`
		Inputs map[string]string `json:"inputs"`
	}
	var mu sync.Mutex
	var dispatched []dispatch
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v3/repos/{owner}/{repo}/actions/workflows/{wf}/dispatches", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+avvio {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Resource not accessible by personal access token"}`))
			return
		}
		var x dispatch
		_ = json.NewDecoder(r.Body).Decode(&x)
		x.Path = r.URL.Path
		mu.Lock()
		dispatched = append(dispatched, x)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/", fg.Handler())
	fgs := httptest.NewServer(mux)
	defer fgs.Close()
	sent := func() []dispatch { mu.Lock(); defer mu.Unlock(); return slices.Clone(dispatched) }

	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	list := func(v any) []any { l, _ := v.([]any); return l }
	const O = "/api/v1/devsecops/ops"

	integ := admin.do("POST", "/api/v1/devsecops/github/integrations", map[string]any{
		"name": "GitHub di prova", "base_url": fgs.URL, "owners": []string{"esempio"}, "auth_mode": "app",
		"app_id": fg.AppID, "installation_id": fg.InstallationID, "private_key": fg.PrivateKeyPEM(), "webhook_secret": "segreto-del-webhook-di-prova",
	}, http.StatusCreated)
	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "ordini-api", "repository": "esempio/ordini-api", "provider": "github"}, "version": "1.0.0", "environment": "staging", "at": "2026-11-30T09:00:00Z"}, http.StatusAccepted)
	admin.do("PUT", O+"/settings", map[string]any{"per_service_hour": 50, "per_tenant_hour": 100, "window_minutes": 0}, http.StatusOK)

	// Il motore GitHub chiede l'integrazione; il file deve stare in .github/workflows.
	in := map[string]any{"kind": "rescan", "name": "Rilancia l'analisi", "engine": "github", "workflow": "regia-rescan.yml", "ref": "main", "trigger_token": avvio}
	admin.do("POST", O+"/catalog", in, http.StatusUnprocessableEntity)
	in["integration_id"] = integ["id"]
	admin.do("POST", O+"/catalog", in, http.StatusUnprocessableEntity)
	in["workflow"] = wf
	act := admin.do("POST", O+"/catalog", in, http.StatusCreated)
	id := act["id"].(string)
	approve := func() string {
		t.Helper()
		chk := admin.do("POST", O+"/catalog/"+id+"/check", nil, http.StatusOK)
		f := list(chk["files"])
		if len(f) != 1 || obj(f[0])["sha"] == "" || obj(f[0])["error"] != "" {
			t.Fatalf("verifica del file su GitHub: %s", jsonString(chk))
		}
		sha := obj(f[0])["sha"].(string)
		admin.do("POST", O+"/catalog/"+id+"/approve", map[string]any{"sha": sha}, http.StatusOK)
		return sha
	}
	sha := approve()

	// Avvio: workflow_dispatch sul ramo del catalogo, con gli input di Regia.
	rescan := map[string]any{"kind": "rescan", "service": "ordini-api"}
	op := admin.do("POST", O+"/requests", rescan, http.StatusAccepted)
	if op["status"] != "running" || op["engine"] != "github" || op["sha"] != sha || op["run_url"] != fgs.URL+"/esempio/ordini-api/actions/workflows/regia-rescan.yml" {
		t.Fatalf("operazione su GitHub: %s", jsonString(op))
	}
	if s := sent(); len(s) != 1 || s[0].Ref != "main" || s[0].Inputs["regia_operation"] != op["code"] ||
		s[0].Path != "/api/v3/repos/esempio/ordini-api/actions/workflows/regia-rescan.yml/dispatches" {
		t.Fatalf("chiamate di avvio: %+v", s)
	}
	bearerDo(t, srv.URL, pipeTok, "POST", O+"/requests/"+op["id"].(string)+"/status", map[string]any{"status": "succeeded"}, http.StatusOK)

	// Il file cambia nel repository: la richiesta si blocca e GitHub non viene chiamato.
	fg.SetFile("esempio/ordini-api", "main", wf, []byte("on: workflow_dispatch\njobs: {}\n"))
	if r := admin.do("POST", O+"/requests", rescan, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.ops_sha_changed" {
		t.Fatalf("file cambiato su GitHub: %s", jsonString(r))
	}
	if len(sent()) != 1 {
		t.Fatalf("avvio con il file cambiato: %+v", sent())
	}
	if approve() == sha {
		t.Fatal("lo SHA del file cambiato è uguale al precedente")
	}

	// Una credenziale di avvio senza il permesso: l'operazione fallisce e lo dice.
	admin.do("PATCH", O+"/catalog/"+id, map[string]any{"trigger_token": "token-senza-permessi"}, http.StatusOK)
	if r := admin.do("POST", O+"/requests", rescan, http.StatusAccepted); r["status"] != "failed" || r["reason"] != "engine_error" || !strings.Contains(r["detail"].(string), "Actions") {
		t.Fatalf("credenziale di avvio senza permesso: %s", jsonString(r))
	}
	// Senza credenziale l'azione torna in sola lettura.
	if a := admin.do("PATCH", O+"/catalog/"+id, map[string]any{"remove_trigger_token": true}, http.StatusOK); a["trigger_set"] != false || a["state"] != "read_only" {
		t.Fatalf("credenziale tolta: %s", jsonString(a))
	}
}
