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

// Viste per ambiente: ogni ambiente conta le CVE della versione che ci gira. Una CVE corretta in
// produzione ma ancora presente in pre resta «da correggere» guardando pre; una versione senza
// analisi è «mai analizzata»; un deploy fallito lascia la versione precedente; le analisi dei
// rami stanno a parte («in arrivo»).
func TestDevsecopsViewsPerEnvironment(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "amb-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ambienti", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	_ = ten
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Risk: risk.Register(eng, ap), Devsecops: devsecops.Register(eng, nil),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini"}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;Ordini;Commercio elettronico\n" +
		"MAG;Magazzino;media;no;pubblici;Ordini;Logistica\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	orders := map[string]any{"name": "orders-api", "application": "ORD"}
	stock := map[string]any{"name": "stock-api", "application": "ORD"}
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, -n).Format(time.RFC3339) }
	push("releases", map[string]any{"service": orders, "version": "1.0.0", "environment": "prod", "at": day(20)})
	push("deployments", map[string]any{"service": orders, "version": "1.0.1", "environment": "prod", "status": "failed", "at": day(1)})
	push("releases", map[string]any{"service": orders, "version": "1.1.0-beta.1", "environment": "pre", "at": day(5)})
	push("deployments", map[string]any{"service": orders, "version": "1.1.0-alpha.3", "environment": "int", "status": "succeeded", "at": day(2)})
	push("releases", map[string]any{"service": stock, "version": "3.0.0", "environment": "prod", "at": day(30)})

	const cveOld, cveNew, cveProd = "CVE-2026-70001", "CVE-2026-70002", "CVE-2026-70003"
	v := func(id, sev, pkg, fix string) map[string]any {
		return map[string]any{"id": id, "severity": sev, "package": pkg, "version": "1.0.0", "fixed_in": fix, "layer": "app"}
	}
	report := func(version, branch string, vs ...any) {
		push("vuln-reports", map[string]any{"service": orders, "version": version, "branch": branch, "scanner": "grype",
			"scanned_at": time.Now().UTC().Format(time.RFC3339), "vulnerabilities": vs})
	}
	report("1.1.0-alpha.3", "", v(cveOld, "critical", "lodash", "4.17.21"), v(cveNew, "critical", "axios", ""))
	report("1.1.0-beta.1", "", v(cveOld, "critical", "lodash", "4.17.21"))
	report("1.0.0", "", v(cveProd, "high", "express", "4.19.2"))
	report("1.2.0-alpha.1", "develop", v(cveNew, "critical", "axios", ""))

	// Senza ambiente si guarda la produzione: solo la CVE della 1.0.0.
	cves := func(q string) string {
		var out []string
		for _, it := range list(admin.do("GET", "/api/v1/devsecops/vuln/items?limit=50"+q, nil, http.StatusOK)["items"]) {
			out = append(out, obj(it)["cve"].(string))
		}
		return strings.Join(out, ",")
	}
	if got := cves(""); got != cveProd {
		t.Fatalf("da correggere senza ambiente: %s", got)
	}
	// In pre gira la beta: la CVE corretta in produzione lì c'è ancora.
	if got := cves("&env=pre"); got != cveOld {
		t.Fatalf("da correggere in pre: %s", got)
	}
	if got := cves("&env=INT&sort=age"); !strings.Contains(got, cveOld) || !strings.Contains(got, cveNew) || strings.Contains(got, cveProd) {
		t.Fatalf("da correggere in int: %s", got)
	}
	if got := cves("&env=*&sort=age"); !strings.Contains(got, cveOld) || !strings.Contains(got, cveNew) || !strings.Contains(got, cveProd) {
		t.Fatalf("da correggere in tutti gli ambienti: %s", got)
	}
	dash := admin.do("GET", "/api/v1/devsecops/vuln/dashboard?env=int", nil, http.StatusOK)
	if k := obj(dash["kpis"]); num(k["critical_open"]) != 2 {
		t.Fatalf("cruscotto per int: %s", jsonString(k))
	}

	// La matrice: int, pre, prod in ordine; la 1.0.1 fallita non sostituisce la 1.0.0.
	m := admin.do("GET", "/api/v1/devsecops/env-matrix", nil, http.StatusOK)
	var envs []string
	for _, e := range list(m["envs"]) {
		envs = append(envs, obj(e)["name"].(string))
	}
	if strings.Join(envs, ",") != "int,pre,prod" || m["has_branches"] != true {
		t.Fatalf("ambienti della matrice: %s", jsonString(m))
	}
	// Un'applicazione senza deploy né analisi non ha righe, ma la matrice la nomina.
	// A matrice vuota (una ricerca che non trova servizi) l'elenco non si ripete.
	if nd := list(admin.do("GET", "/api/v1/devsecops/env-matrix?q=nessun-servizio-si-chiama-cosi", nil, http.StatusOK)["no_data"]); len(nd) > 1 {
		seen := map[string]bool{}
		for _, x := range nd {
			k, _ := obj(x)["ref"].(string)
			if seen[k] {
				t.Fatalf("applicazione senza dati ripetuta: %s", jsonString(nd))
			}
			seen[k] = true
		}
	}
	if nd := list(m["no_data"]); len(nd) != 1 || obj(nd[0])["title"] != "Magazzino" {
		t.Fatalf("applicazioni senza dati: %s", jsonString(m["no_data"]))
	}
	apps := list(m["apps"])
	if len(apps) != 1 || obj(apps[0])["title"] != "Gestione ordini" || len(list(obj(apps[0])["services"])) != 2 {
		t.Fatalf("applicazioni: %s", jsonString(apps))
	}
	svc := map[string]map[string]any{}
	for _, s := range list(obj(apps[0])["services"]) {
		svc[obj(s)["name"].(string)] = obj(s)
	}
	cell := func(s, env string) map[string]any { return obj(obj(svc[s]["cells"])[env]) }
	if c := cell("orders-api", "prod"); c["version"] != "1.0.0" || num(c["high"]) != 1 || num(c["critical"]) != 0 || obj(c["failed"])["version"] != "1.0.1" {
		t.Fatalf("prod di orders-api: %s", jsonString(c))
	}
	if c := cell("orders-api", "int"); num(c["critical"]) != 2 || num(c["fixable_critical"]) != 1 || c["analyzed"] != true {
		t.Fatalf("int di orders-api: %s", jsonString(c))
	}
	if c := cell("stock-api", "prod"); c["analyzed"] != false || c["version"] != "3.0.0" || c["other_scan"] != nil {
		t.Fatalf("prod di stock-api: %s", jsonString(c))
	}
	if b := list(svc["orders-api"]["branches"]); len(b) != 1 || obj(b[0])["branch"] != "develop" || num(obj(b[0])["critical"]) != 1 {
		t.Fatalf("rami di orders-api: %s", jsonString(b))
	}

	// Per ambiente: team × ambiente e le versioni mai analizzate.
	be := admin.do("GET", "/api/v1/devsecops/vuln/by-env", nil, http.StatusOK)
	sum := map[string]map[string]any{}
	for _, s := range list(be["summary"]) {
		sum[obj(s)["name"].(string)] = obj(s)
	}
	if num(sum["int"]["critical"]) != 2 || num(sum["pre"]["critical"]) != 1 || num(sum["prod"]["high"]) != 1 || num(sum["prod"]["never_analyzed"]) != 1 {
		t.Fatalf("riepilogo per ambiente: %s", jsonString(sum))
	}
	if n := list(be["never_analyzed"]); len(n) != 1 || obj(n[0])["service"] != "stock-api" {
		t.Fatalf("mai analizzate: %s", jsonString(n))
	}
	if tm := list(be["teams"]); len(tm) != 1 || obj(tm[0])["team"] != "Ordini" || num(obj(obj(obj(tm[0])["cells"])["int"])["critical"]) != 2 {
		t.Fatalf("mappa team × ambiente: %s", jsonString(tm))
	}
	// «Da fare» di chi decide da sicurezza: la sola aperta in produzione è già corretta nella versione che
	// aspetta il rilascio, quindi non c'è niente da gestire senza responsabile (come dice la pagina).
	todo := admin.do("GET", "/api/v1/todo", nil, http.StatusOK)
	if todo["unowned_vulns"] != nil {
		t.Fatalf("vulnerabilità senza assegnatario in Da fare: %s", jsonString(todo["unowned_vulns"]))
	}
	// Un'analisi di un'altra versione di stock-api: la 3.0.0 resta «mai analizzata», ma la matrice
	// dice quale versione è stata analizzata invece.
	push("vuln-reports", map[string]any{"service": stock, "version": "3.1.0", "scanner": "grype",
		"scanned_at": time.Now().UTC().Format(time.RFC3339), "vulnerabilities": []any{}})
	m = admin.do("GET", "/api/v1/devsecops/env-matrix?q=stock", nil, http.StatusOK)
	sc := obj(obj(obj(list(obj(list(m["apps"])[0])["services"])[0])["cells"])["prod"])
	if sc["analyzed"] != false || obj(sc["other_scan"])["version"] != "3.1.0" {
		t.Fatalf("altra versione analizzata di stock-api: %s", jsonString(sc))
	}

	// Un rilievo di penetration test inserito a mano: non ha servizio né versione, ma sta
	// nell'elenco (anche guardando un ambiente), prende team e scadenza dall'applicazione e si
	// lavora come le altre. Lo stesso identificativo sulla stessa applicazione non si doppia.
	const M = "/api/v1/devsecops/vuln/manual"
	admin.do("POST", M, map[string]any{"application": "MAG", "kind": "pentest", "severity": "high"}, http.StatusUnprocessableEntity)
	admin.do("POST", M, map[string]any{"application": "NON-C-E", "kind": "pentest", "severity": "high", "title": "x"}, http.StatusUnprocessableEntity)
	man := admin.do("POST", M, map[string]any{"application": "MAG", "kind": "pentest", "severity": "critical", "reference": "pt-2026-07",
		"title": "Accesso alle giacenze senza autenticazione", "description": "L'endpoint /stock risponde senza token.", "reporter": "Verifiche Srl",
		"url": "https://example.test/rapporto"}, http.StatusCreated)
	if man["cve"] != "PT-2026-07" || man["application"] != "Magazzino" || man["team"] != "Ordini" || man["due_at"] == nil || man["service"] != nil ||
		obj(man["manual"])["kind"] != "pentest" || obj(man["manual"])["reporter"] != "Verifiche Srl" || len(list(man["events"])) != 1 {
		t.Fatalf("rilievo a mano: %s", jsonString(man))
	}
	admin.do("POST", M, map[string]any{"application": "MAG", "kind": "audit", "severity": "low", "reference": "PT-2026-07", "title": "doppio"}, http.StatusUnprocessableEntity)
	auto := admin.do("POST", M, map[string]any{"application": "ORD", "kind": "audit", "severity": "medium", "title": "Registro degli accessi incompleto"}, http.StatusCreated)
	if ref, _ := auto["cve"].(string); !strings.HasPrefix(ref, "AUD-") {
		t.Fatalf("identificativo assegnato da Regia: %v", auto["cve"])
	}
	for _, q := range []string{"", "&env=prod", "&env=*"} {
		l := admin.do("GET", "/api/v1/devsecops/vuln/items?limit=50&q=pt-2026-07"+q, nil, http.StatusOK)
		if len(list(l["items"])) != 1 {
			t.Fatalf("rilievo a mano nell'elenco con %q: %s", q, jsonString(l))
		}
	}
	// Per rimedio: i rilievi a mano non entrano in un gruppo, ma si contano e lo si dice.
	if rem := admin.do("GET", "/api/v1/devsecops/vuln/remedies", nil, http.StatusOK); num(rem["manual"]) != 2 {
		t.Fatalf("rilievi a mano contati tra i rimedi: %v", rem["manual"])
	}
	admin.do("POST", "/api/v1/devsecops/vuln/bulk", map[string]any{"ids": []string{man["id"].(string)}, "action": "take"}, http.StatusOK)
	if got := admin.do("GET", "/api/v1/devsecops/vuln/items/"+man["id"].(string), nil, http.StatusOK); got["stage"] != "taken" {
		t.Fatalf("rilievo a mano preso in carico: %s", jsonString(got))
	}
}
