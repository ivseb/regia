//go:build devtools

package itest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Fornitori delegati e perimetro per applicazione (migrazione 0231, api/suppliers.go).
//
// Un fornitore entra in Regia con il secondo fattore, non ha ruoli né gruppi, vede e lavora solo
// le vulnerabilità delle applicazioni affidate al suo fornitore finché l'affidamento è in corso;
// non chiude le critiche; le notifiche fuori perimetro non gli arrivano. La prova di fuga chiama
// ogni API registrata nel server come fornitore: fuori dall'elenco consentito, tutte rispondono
// «fuori perimetro» (404 perimeter.outside), comprese quelle che verranno aggiunte in futuro.
func TestProvidersScope(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "forn-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Fornitori", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()})
	if err != nil {
		t.Fatal(err)
	}
	email := func(n string) string { return n + "@" + slug + ".test" }
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: email("lead"), Name: "Lead", Password: testPassword, Roles: []string{"editor"}}); err != nil {
		t.Fatal(err)
	}
	paoloID, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: email("paolo"), Name: "Paolo del fornitore", Password: testPassword, MemberType: "supplier"})
	if err != nil {
		t.Fatal(err)
	}

	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	dso := devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, email("admin"), testPassword)
	lead := login(t, srv.URL, email("lead"), testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	// --- Catalogo e vulnerabilità: ORD (team Ordini, referente lead) con una critica, un'alta e
	// una media; WEB con una media e una bassa.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": lead.member}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;critica;sì;personali;Ordini;Commercio elettronico\n" +
		"WEB;Vetrina web;media;no;pubblici;;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	appKey := map[string]string{}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		appKey[obj(a)["code"].(string)] = obj(a)["key"].(string)
	}
	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	match := func(id, sev, pkg string) map[string]any {
		return map[string]any{"vulnerability": map[string]any{"id": id, "severity": sev},
			"artifact": map[string]any{"name": pkg, "version": "1.0.0", "type": "npm", "purl": "pkg:npm/" + pkg + "@1.0.0"}}
	}
	orders := map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}
	web := map[string]any{"name": "shop-web", "repository": "shop/shop-web", "application": "WEB"}
	for _, svc := range []map[string]any{orders, web} {
		push("releases", map[string]any{"service": svc, "version": "1.0.0", "environment": "prod", "at": "2026-11-20T09:00:00Z"})
	}
	push("vuln-reports", map[string]any{"service": orders, "version": "1.0.0", "scanned_at": "2026-11-20T08:10:00Z", "report": map[string]any{"matches": []any{
		match("CVE-2026-41001", "Critical", "lodash"), match("CVE-2026-41002", "High", "express"), match("CVE-2026-41003", "Medium", "moment")}}})
	push("vuln-reports", map[string]any{"service": web, "version": "1.0.0", "scanned_at": "2026-11-20T08:20:00Z", "report": map[string]any{"matches": []any{
		match("CVE-2026-41010", "Medium", "react"), match("CVE-2026-41011", "Low", "nginx")}}})
	finding := map[string]string{} // CVE -> id
	for _, it := range list(admin.do("GET", "/api/v1/devsecops/vuln/items?stage=all&limit=50", nil, http.StatusOK)["items"]) {
		finding[obj(it)["cve"].(string)] = obj(it)["id"].(string)
	}
	if len(finding) != 5 {
		t.Fatalf("vulnerabilità di partenza: %v", finding)
	}

	// --- Il fornitore e le sue persone ------------------------------------------------------------
	lead.do("POST", "/api/v1/suppliers", map[string]any{"name": "Nordsoft"}, http.StatusForbidden) // non amministra
	sup := admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "  Nordsoft  ", "note": "Contratto quadro 2026"}, http.StatusCreated)
	supID := sup["id"].(string)
	if sup["name"] != "Nordsoft" {
		t.Fatalf("nome ripulito: %v", sup)
	}
	admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "nordsoft"}, http.StatusUnprocessableEntity) // già esiste
	if _, err := d.Owner.Exec(ctx, "insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)", ten.TenantID, supID, paoloID); err != nil {
		t.Fatal(err)
	}
	// Invito dall'API: membro di tipo fornitore, legato al fornitore, senza gruppi (nemmeno «tutti»).
	inv := admin.do("POST", "/api/v1/suppliers/"+supID+"/members", map[string]any{"email": email("giulia"), "display_name": "Giulia del fornitore"}, http.StatusCreated)
	var typ string
	var groups, linked int
	if err := d.Owner.QueryRow(ctx, `select m.member_type, (select count(*) from group_members g where g.member_id = m.id),
		(select count(*) from unit_members s where s.member_id = m.id and s.unit_id = $2) from members m where m.id = $1`,
		inv["member_id"], supID).Scan(&typ, &groups, &linked); err != nil {
		t.Fatal(err)
	}
	if typ != "supplier" || groups != 0 || linked != 1 {
		t.Fatalf("persona invitata: tipo %s, gruppi %d, legata %d", typ, groups, linked)
	}
	// Nessun ruolo né gruppo a una persona del fornitore, nemmeno dall'amministrazione.
	var editorRole string
	for _, it := range list(admin.do("GET", "/api/v1/admin/roles", nil, http.StatusOK)["items"]) {
		if obj(it)["key"] == "editor" {
			editorRole = obj(it)["id"].(string)
		}
	}
	if r := admin.do("POST", "/api/v1/admin/roles/"+editorRole+"/assignments", map[string]any{"member_id": paoloID}, http.StatusUnprocessableEntity); r["code"] != "validation.supplier_no_roles" {
		t.Fatalf("ruolo al fornitore: %v", r)
	}
	grp := admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Revisori"}, http.StatusCreated)["id"].(string)
	admin.do("POST", "/api/v1/admin/groups/"+grp+"/members", map[string]any{"member_id": paoloID}, http.StatusUnprocessableEntity)
	if _, err := d.Owner.Exec(ctx, `insert into role_assignments (tenant_id, id, role_id, member_id) values ($1, gen_random_uuid(), $2, $3)`,
		ten.TenantID, editorRole, paoloID); err == nil || !strings.Contains(err.Error(), "fornitore") {
		t.Fatalf("il database deve rifiutare il ruolo: %v", err)
	}

	// --- Accesso: il secondo fattore è obbligatorio ----------------------------------------------
	paolo := anonClient(t, srv.URL)
	r := paolo.do("POST", "/api/v1/auth/login", map[string]any{"email": email("paolo"), "password": testPassword}, http.StatusOK)
	if r["mfa_required"] != true || r["mfa_setup"] != true {
		t.Fatalf("il fornitore deve attivare l'MFA: %v", r)
	}
	setup := paolo.do("POST", "/api/v1/auth/mfa/setup", nil, http.StatusOK)
	done := paolo.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, http.StatusOK)
	active := obj(obj(done["me"])["active_tenant"])
	if active["member_type"] != "supplier" || len(list(active["permissions"])) != 0 {
		t.Fatalf("sessione del fornitore senza permessi: %v", active)
	}
	paolo.member = paoloID

	// --- Senza affidamenti il perimetro è vuoto --------------------------------------------------
	portal := paolo.do("GET", "/api/v1/supplier-portal", nil, http.StatusOK)
	if portal["supplier"] != "Nordsoft" || len(list(portal["applications"])) != 0 {
		t.Fatalf("portale vuoto: %v", portal)
	}
	if v := paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities", nil, http.StatusOK); num(v["total"]) != 0 {
		t.Fatalf("nessuna vulnerabilità senza affidamenti: %v", v)
	}
	admin.do("GET", "/api/v1/supplier-portal", nil, http.StatusForbidden) // il portale è per i fornitori

	// --- Affidamento di ORD: date obbligatorie, al massimo un anno, una volta sola ----------------
	today := time.Now()
	day := func(d int) string { return today.AddDate(0, 0, d).Format(time.DateOnly) }
	assign := func(body map[string]any, want int) map[string]any {
		return admin.do("POST", "/api/v1/suppliers/"+supID+"/assignments", body, want)
	}
	assign(map[string]any{"application": appKey["ORD"]}, http.StatusUnprocessableEntity)                      // manca la fine
	assign(map[string]any{"application": appKey["ORD"], "ends_on": day(400)}, http.StatusUnprocessableEntity) // oltre un anno
	assign(map[string]any{"application": "NIENTE-1", "ends_on": day(90)}, http.StatusUnprocessableEntity)     // non è un'applicazione
	lead.do("POST", "/api/v1/suppliers/"+supID+"/assignments", map[string]any{"application": appKey["ORD"], "ends_on": day(90)}, http.StatusForbidden)
	ord := assign(map[string]any{"application": appKey["ORD"], "ends_on": day(90), "note": "Manutenzione evolutiva"}, http.StatusCreated)
	if ord["state"] != "active" || ord["application_key"] != appKey["ORD"] {
		t.Fatalf("affidamento: %v", ord)
	}
	assign(map[string]any{"application": appKey["ORD"], "ends_on": day(30)}, http.StatusUnprocessableEntity) // già affidata
	// A chi è affidata l'applicazione: lo vede chi legge l'organizzazione.
	if a := lead.do("GET", "/api/v1/supplier-assignments?application="+appKey["ORD"], nil, http.StatusOK); len(list(a["items"])) != 1 || a["can_manage"] != false {
		t.Fatalf("affidamenti dell'applicazione: %v", a)
	}

	// --- Il fornitore vede solo ORD ---------------------------------------------------------------
	portal = paolo.do("GET", "/api/v1/supplier-portal", nil, http.StatusOK)
	apps := list(portal["applications"])
	if len(apps) != 1 || obj(apps[0])["key"] != appKey["ORD"] || num(obj(apps[0])["critical"]) != 1 || num(obj(apps[0])["high"]) != 1 ||
		obj(apps[0])["team"] != "Ordini" || obj(apps[0])["ends_on"] != day(90) {
		t.Fatalf("applicazioni del fornitore: %v", apps)
	}
	vs := paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities?limit=50", nil, http.StatusOK)
	if num(vs["total"]) != 3 {
		t.Fatalf("vulnerabilità del perimetro: %v", vs)
	}
	for _, it := range list(vs["items"]) {
		if obj(it)["application_key"] != appKey["ORD"] {
			t.Fatalf("fuori perimetro nell'elenco: %v", it)
		}
	}
	// Il filtro per applicazione non apre altro: chiedere WEB non restituisce nulla.
	if v := paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities?application="+appKey["WEB"], nil, http.StatusOK); num(v["total"]) != 0 {
		t.Fatalf("WEB tramite il filtro: %v", v)
	}
	paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities/"+finding["CVE-2026-41003"], nil, http.StatusOK)
	paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities/"+finding["CVE-2026-41010"], nil, http.StatusNotFound)
	paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities/non-esiste", nil, http.StatusNotFound)

	// --- Lavoro: prende in carico e risolve, ma non chiude le critiche né segna falsi positivi -----
	act := func(action string, want int, cves ...string) map[string]any {
		ids := []string{}
		for _, c := range cves {
			ids = append(ids, finding[c])
		}
		return paolo.do("POST", "/api/v1/supplier-portal/vulnerabilities/actions", map[string]any{"ids": ids, "action": action, "note": "dal fornitore"}, want)
	}
	if res := act("take", http.StatusOK, "CVE-2026-41001", "CVE-2026-41003"); num(res["changed"]) != 2 {
		t.Fatalf("presa in carico: %v", res)
	}
	if res := act("resolve", http.StatusOK, "CVE-2026-41001"); num(res["changed"]) != 0 || num(res["reserved"]) != 1 {
		t.Fatalf("la critica la chiude chi ne risponde: %v", res)
	}
	if res := act("resolve", http.StatusOK, "CVE-2026-41003"); num(res["changed"]) != 1 {
		t.Fatalf("risolta la media: %v", res)
	}
	act("false_positive", http.StatusUnprocessableEntity, "CVE-2026-41002")
	act("assign", http.StatusUnprocessableEntity, "CVE-2026-41002")
	act("take", http.StatusNotFound, "CVE-2026-41010")                   // WEB
	act("take", http.StatusNotFound, "CVE-2026-41002", "CVE-2026-41010") // una fuori perimetro blocca tutto
	det := admin.do("GET", "/api/v1/devsecops/vuln/items/"+finding["CVE-2026-41001"], nil, http.StatusOK)
	if det["stage"] != "taken" || det["assignee_id"] != paoloID {
		t.Fatalf("presa in carico dal fornitore: %v", det)
	}

	// --- Notifiche: solo le vulnerabilità delle applicazioni affidate ------------------------------
	var ordID, webID string
	if err := d.Owner.QueryRow(ctx, "select (select id::text from elements where tenant_id = $3 and ref = $1), (select id::text from elements where tenant_id = $3 and ref = $2)",
		appKey["ORD"], appKey["WEB"], ten.TenantID).Scan(&ordID, &webID); err != nil {
		t.Fatal(err)
	}
	for _, n := range []struct{ kind, el string }{{"comment", ordID}, {"vulnerability", webID}, {"vulnerability", ordID}, {"approval", ""}} {
		if _, err := d.Owner.Exec(ctx, `insert into notifications (tenant_id, member_id, element_id, kind) values ($1, $2, nullif($3, '')::uuid, $4)`,
			ten.TenantID, paoloID, n.el, n.kind); err != nil {
			t.Fatal(err)
		}
	}
	var kept int
	if err := d.Owner.QueryRow(ctx, "select count(*) from notifications where member_id = $1", paoloID).Scan(&kept); err != nil || kept != 1 {
		t.Fatalf("notifiche al fornitore: %d (%v), attesa solo quella della vulnerabilità di ORD", kept, err)
	}

	// --- La prova di fuga: ogni API fuori dall'elenco risponde «fuori perimetro» -------------------
	routes := apiRoutes(t)
	if len(routes) < 500 {
		t.Fatalf("trovate solo %d rotte: la scansione non funziona più", len(routes))
	}
	allowed := func(method, path string) bool {
		switch {
		case strings.HasPrefix(path, "/api/v1/auth/"), strings.HasPrefix(path, "/api/v1/me/mfa"), strings.HasPrefix(path, "/api/v1/supplier-portal"):
			return true
		case strings.HasPrefix(path, "/api/v1/notifications"):
			return true
		}
		return slices.Contains([]string{"GET /api/v1/health", "GET /api/v1/me", "GET /api/v1/me/account", "POST /api/v1/me/tenant",
			"GET /api/v1/me/language", "PUT /api/v1/me/language", "GET /api/v1/me/preferences", "PUT /api/v1/me/preferences",
			"GET /api/v1/me/notification-prefs", "PUT /api/v1/me/notification-prefs"}, method+" "+path)
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	var leaks []string
	checked := 0
	for _, rt := range append(routes, route{"POST", api.MCPPath}, route{"GET", "/api/v1/route-che-non-esiste"}) {
		if allowed(rt.method, rt.path) {
			continue
		}
		path := param.ReplaceAllString(rt.path, finding["CVE-2026-41010"])
		status, code := rawCall(t, paolo, rt.method, path)
		checked++
		if status != http.StatusNotFound || code != "perimeter.outside" {
			leaks = append(leaks, rt.method+" "+rt.path+" → "+http.StatusText(status)+" "+code)
		}
	}
	if len(leaks) > 0 {
		t.Fatalf("il fornitore raggiunge %d API fuori dal perimetro:\n  %s", len(leaks), strings.Join(leaks, "\n  "))
	}
	t.Logf("prova di fuga: %d API controllate", checked)
	// Le API consentite che leggono dati restano nel perimetro.
	paolo.do("GET", "/api/v1/notifications", nil, http.StatusOK)
	paolo.do("GET", "/api/v1/me", nil, http.StatusOK)

	// --- Revoca e scadenza chiudono il perimetro --------------------------------------------------
	lead.do("POST", "/api/v1/supplier-assignments/"+ord["id"].(string)+"/revoke", map[string]any{}, http.StatusForbidden)
	rev := admin.do("POST", "/api/v1/supplier-assignments/"+ord["id"].(string)+"/revoke", map[string]any{"note": "fine contratto"}, http.StatusOK)
	if rev["state"] != "revoked" {
		t.Fatalf("revoca: %v", rev)
	}
	if v := paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities", nil, http.StatusOK); num(v["total"]) != 0 {
		t.Fatalf("dopo la revoca: %v", v)
	}
	paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities/"+finding["CVE-2026-41001"], nil, http.StatusNotFound)
	web2 := assign(map[string]any{"application": webID, "ends_on": day(10)}, http.StatusCreated)
	if v := paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities", nil, http.StatusOK); num(v["total"]) != 2 {
		t.Fatalf("WEB affidata: %v", v)
	}
	if _, err := d.Owner.Exec(ctx, "update role_assignments set valid_from = current_date - 20, expires_at = current_date where id = $1", web2["id"]); err != nil {
		t.Fatal(err)
	}
	if v := paolo.do("GET", "/api/v1/supplier-portal/vulnerabilities", nil, http.StatusOK); num(v["total"]) != 0 {
		t.Fatalf("affidamento scaduto: %v", v)
	}
	// Archiviato il fornitore, niente più affidamenti nuovi.
	admin.do("PATCH", "/api/v1/suppliers/"+supID, map[string]any{"archived": true}, http.StatusOK)
	assign(map[string]any{"application": appKey["ORD"], "ends_on": day(30)}, http.StatusUnprocessableEntity)
	got := admin.do("GET", "/api/v1/suppliers/"+supID, nil, http.StatusOK)
	if len(list(got["people"])) != 2 || len(list(got["assignments"])) != 2 {
		t.Fatalf("scheda del fornitore: %v", got)
	}
	// Il registro tiene creazione, affidamenti e revoca.
	var logged int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action in ('supplier.create', 'supplier.assign', 'supplier.revoke', 'supplier.update')`,
		ten.TenantID).Scan(&logged); err != nil || logged != 5 {
		t.Fatalf("registro: %d (%v)", logged, err)
	}
}

type route struct{ method, path string }

// La prova del perimetro e quella dell’amministratore leggono le rotte dai
// sorgenti, così esercitano anche i gestori spostati in un sottopacchetto.
func apiRoutes(t *testing.T) []route {
	t.Helper()
	routes, err := readAPIRoutes(os.DirFS(filepath.Join("..", "api")))
	if err != nil {
		t.Fatal(err)
	}
	return routes
}

func readAPIRoutes(src fs.FS) ([]route, error) {
	re := regexp.MustCompile(`"(GET|POST|PUT|PATCH|DELETE) (/api/v1/[^"\s]*)"`)
	seen := map[route]bool{}
	var out []route
	err := fs.WalkDir(src, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if !d.Type().IsRegular() {
			return &fs.PathError{Op: "read", Path: path, Err: fs.ErrInvalid}
		}
		data, err := fs.ReadFile(src, path)
		if err != nil {
			return err
		}
		for _, m := range re.FindAllSubmatch(data, -1) {
			rt := route{string(m[1]), string(m[2])}
			if !seen[rt] {
				seen[rt] = true
				out = append(out, rt)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func TestAPIRoutesInSubpackages(t *testing.T) {
	sources := fstest.MapFS{
		"routes.go":             {Data: []byte(`mux.HandleFunc("GET /api/v1/me", authed(s.me))`)},
		"demand/routes.go":      {Data: []byte(`mux.HandleFunc("POST /api/v1/demand/requests", shared.InTenant(s.createRequest))`)},
		"team/work/routes.go":   {Data: []byte(`mux.HandleFunc("PUT /api/v1/teams/{id}", shared.Can(perm, s.saveTeam))`)},
		"team/work/alias.go":    {Data: []byte(`"PUT /api/v1/teams/{id}"`)},
		"demand/routes_test.go": {Data: []byte(`"DELETE /api/v1/test"`)},
		"routes.txt":            {Data: []byte(`"DELETE /api/v1/example"`)},
	}
	got, err := readAPIRoutes(sources)
	if err != nil {
		t.Fatal(err)
	}
	want := []route{{"POST", "/api/v1/demand/requests"}, {"GET", "/api/v1/me"}, {"PUT", "/api/v1/teams/{id}"}}
	if !slices.Equal(got, want) {
		t.Fatalf("rotte raccolte: %v, attese %v", got, want)
	}
}

// rawCall chiama l'API senza fermare il test e restituisce stato e codice del problema.
func rawCall(t *testing.T, u *user, method, path string) (int, string) {
	t.Helper()
	var body io.Reader
	if method != http.MethodGet && method != http.MethodDelete {
		body = bytes.NewReader([]byte("{}"))
	}
	req, err := http.NewRequest(method, u.base+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := u.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var pr struct {
		Code string `json:"code"`
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &pr)
	return resp.StatusCode, pr.Code
}
