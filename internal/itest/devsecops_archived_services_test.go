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

// Un servizio si archivia e si ripristina (mai si cancella): archiviato sparisce da matrice, vulnerabilità,
// pipeline e verifica dei file delle azioni consentite, non si avviano azioni su di lui; i dati che la
// pipeline continua a inviare si accettano e il servizio resta archiviato; solo chi configura può farlo e
// ogni passaggio è nell'audit.
func TestDevsecopsServiziArchiviati(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "arc-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	email := func(n string) string { return n + "@" + slug + ".test" }
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Archivio", AdminEmail: email("admin"), AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range [][]string{{"lettore", "viewer"}, {"sic", "security_ops"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: email(m[0]), Name: m[0], Password: testPassword, Roles: []string{m[1]}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dso := devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Risk: risk.Register(eng, ap), Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin, lettore, sic := login(t, srv.URL, email("admin"), testPassword), login(t, srv.URL, email("lettore"), testPassword), login(t, srv.URL, email("sic"), testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"PAG;Pagamenti;alta;no;pubblici;;Commercio elettronico\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	api1 := map[string]any{"name": "payments-api", "repository": "shop/payments-api", "application": "PAG"}
	web := map[string]any{"name": "payments-web", "repository": "shop/payments-web", "application": "PAG"}
	now := time.Now().UTC().Truncate(time.Second)
	sendAll := func(version string) {
		for _, s := range []map[string]any{api1, web} {
			push("releases", map[string]any{"service": s, "version": version, "environment": "staging", "at": now.Format(time.RFC3339)})
			push("vuln-reports", map[string]any{"service": s, "version": version, "scanner": "grype", "scanned_at": now.Format(time.RFC3339),
				"vulnerabilities": []any{map[string]any{"id": "CVE-2026-70001", "severity": "high", "package": "lodash", "version": "1.0.0", "layer": "app"}}})
		}
	}
	sendAll("1.0.0")

	inMatrix := func(name string) bool {
		return strings.Contains(jsonString(admin.do("GET", "/api/v1/devsecops/env-matrix", nil, http.StatusOK)), `"name":"`+name+`"`)
	}
	vulnsOf := func(name string) (n int) {
		for _, it := range list(admin.do("GET", "/api/v1/devsecops/vuln/items?stage=all&limit=50", nil, http.StatusOK)["items"]) {
			if obj(it)["service"] == name {
				n++
			}
		}
		return n
	}
	var appKey string
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		appKey = obj(a)["key"].(string)
	}
	pipelines := func() (names []string) {
		for _, it := range list(admin.do("GET", "/api/v1/devsecops/elements/"+appKey+"/pipelines", nil, http.StatusOK)["services"]) {
			names = append(names, obj(it)["name"].(string))
		}
		return names
	}
	cfg := func(name string) map[string]any {
		for _, it := range list(admin.do("GET", "/api/v1/devsecops/config", nil, http.StatusOK)["services"]) {
			if obj(it)["name"] == name {
				return obj(it)
			}
		}
		t.Fatalf("servizio %s assente dalla configurazione", name)
		return nil
	}
	if !inMatrix("payments-web") || vulnsOf("payments-web") != 1 || len(pipelines()) != 2 {
		t.Fatalf("stato di partenza: matrice %v, vulnerabilità %d, pipeline %v", inMatrix("payments-web"), vulnsOf("payments-web"), pipelines())
	}

	// Azione consentita: la verifica dei file legge un file per servizio.
	const O = "/api/v1/devsecops/ops"
	act := sic.do("POST", O+"/catalog", map[string]any{"kind": "rescan", "name": "Rilancia l'analisi", "engine": "simulated", "workflow": "regia-rescan.yml", "ref": "main"}, http.StatusCreated)
	actID := act["id"].(string)
	sic.do("PATCH", O+"/catalog/"+actID, map[string]any{"trigger_token": "token-di-prova"}, http.StatusOK)
	chk := sic.do("POST", O+"/catalog/"+actID+"/check", nil, http.StatusOK)
	if len(list(chk["files"])) != 2 {
		t.Fatalf("file da verificare prima: %s", jsonString(chk))
	}
	svcID := cfg("payments-web")["id"].(string)

	// Chi non può configurare non archivia; con la nota facoltativa, chi può sì.
	lettore.do("PATCH", "/api/v1/devsecops/services/"+svcID, map[string]any{"archived": true}, http.StatusForbidden)
	if cfg("payments-web")["archived_at"] != nil {
		t.Fatal("archiviato da chi non poteva")
	}
	admin.do("PATCH", "/api/v1/devsecops/services/"+svcID, map[string]any{"archived": true, "note": "dismesso"}, http.StatusOK)
	c := cfg("payments-web")
	if c["archived_at"] == nil || c["archived_note"] != "dismesso" {
		t.Fatalf("servizio archiviato: %v", c)
	}
	absent := func(when string) {
		t.Helper()
		if inMatrix("payments-web") || vulnsOf("payments-web") != 0 || len(pipelines()) != 1 {
			t.Fatalf("%s: matrice %v, vulnerabilità %d, pipeline %v", when, inMatrix("payments-web"), vulnsOf("payments-web"), pipelines())
		}
		if !inMatrix("payments-api") || vulnsOf("payments-api") != 1 {
			t.Fatalf("%s: l'altro servizio doveva restare", when)
		}
		chk := sic.do("POST", O+"/catalog/"+actID+"/check", nil, http.StatusOK)
		if f := list(chk["files"]); len(f) != 1 || obj(f[0])["service"] != "payments-api" {
			t.Fatalf("%s: file da verificare: %s", when, jsonString(chk))
		}
	}
	absent("dopo l'archiviazione")

	// Nessuna azione su un servizio archiviato.
	sic.do("POST", O+"/catalog/"+actID+"/approve", map[string]any{"sha": obj(list(sic.do("POST", O+"/catalog/"+actID+"/check", nil, http.StatusOK)["files"])[0])["sha"]}, http.StatusOK)
	r := admin.do("POST", O+"/requests", map[string]any{"kind": "rescan", "service": "payments-web"}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.devsecops.service_archived" {
		t.Fatalf("azione su un servizio archiviato: %s", jsonString(r))
	}

	// La pipeline continua a inviare: i dati si accettano, il servizio resta archiviato e si vede che è attivo.
	sendAll("1.1.0")
	c = cfg("payments-web")
	if c["archived_at"] == nil || c["last_seen_at"] == nil {
		t.Fatalf("dopo un nuovo invio: %v", c)
	}
	absent("dopo un nuovo invio")

	// Ripristino a mano: il servizio torna dove era, con lo storico intero.
	lettore.do("PATCH", "/api/v1/devsecops/services/"+svcID, map[string]any{"archived": false}, http.StatusForbidden)
	admin.do("PATCH", "/api/v1/devsecops/services/"+svcID, map[string]any{"archived": false}, http.StatusOK)
	if c = cfg("payments-web"); c["archived_at"] != nil || c["archived_note"] != nil {
		t.Fatalf("servizio ripristinato: %v", c)
	}
	if !inMatrix("payments-web") || vulnsOf("payments-web") == 0 || len(pipelines()) != 2 {
		t.Fatalf("dopo il ripristino: matrice %v, vulnerabilità %d, pipeline %v", inMatrix("payments-web"), vulnsOf("payments-web"), pipelines())
	}
	if chk = sic.do("POST", O+"/catalog/"+actID+"/check", nil, http.StatusOK); len(list(chk["files"])) != 2 {
		t.Fatalf("file da verificare dopo il ripristino: %s", jsonString(chk))
	}

	// Ripetere lo stesso stato non scrive nell'audit; archiviazione e ripristino sì, una volta ciascuno.
	admin.do("PATCH", "/api/v1/devsecops/services/"+svcID, map[string]any{"archived": false}, http.StatusOK)
	for action, want := range map[string]int{"devsecops.service.archive": 1, "devsecops.service.restore": 1} {
		var n int
		if err := d.Owner.QueryRow(ctx, "select count(*) from audit_log where tenant_id = $1 and action = $2 and entity_id::text = $3", ten.TenantID, action, svcID).Scan(&n); err != nil || n != want {
			t.Fatalf("audit %s: %d (%v), attesi %d", action, n, err, want)
		}
	}
}
