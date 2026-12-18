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

// Metriche di consegna spiegate: con ?explain=1 il cruscotto dice cosa ha contato ogni metrica
// nell'ultimo periodo concluso (per servizio e per fonte), cosa manca quando è vuota, e i deploy
// riusciti per ambiente. I numeri restano quelli della produzione.
func TestDevsecopsExplainedMetrics(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "mts-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Metriche spiegate", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dso := devsecops.Register(eng, nil)
	dso.Now = func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC) }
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
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;;Commercio elettronico\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	orders := map[string]any{"name": "orders-api", "application": "ORD"}
	stock := map[string]any{"name": "stock-api", "application": "ORD"}
	ts := func(day, hour int) string {
		return time.Date(2026, 11, day, hour, 0, 0, 0, time.UTC).Format(time.RFC3339)
	}
	ok := []map[string]any{{"name": "test", "mode": "block", "outcome": "passed"}}

	// Novembre: tre rilasci in produzione (uno solo con l'esito dei controlli del commit, quindi
	// con un inizio del lead time), un deploy in pre; nessun incidente.
	push("check-runs", map[string]any{"service": orders, "commit": "c1", "run_id": "r1", "verdict": "passed", "checks": ok, "at": ts(2, 8)})
	push("releases", map[string]any{"service": orders, "version": "1.0.0", "commit": "c1", "environment": "prod", "at": ts(4, 10)})
	push("deployments", map[string]any{"service": orders, "environment": "pre", "version": "1.1.0", "status": "succeeded", "at": ts(8, 10)})
	push("releases", map[string]any{"service": orders, "version": "1.1.0", "environment": "prod", "at": ts(10, 10)})
	push("releases", map[string]any{"service": stock, "version": "3.0.0", "environment": "prod", "at": ts(12, 10)})

	// Senza explain la risposta resta com'era.
	if d0 := admin.do("GET", "/api/v1/devsecops/dora?period=month", nil, http.StatusOK); d0["explain"] != nil {
		t.Fatalf("explain senza richiesta: %s", jsonString(d0["explain"]))
	}
	ex := obj(admin.do("GET", "/api/v1/devsecops/dora?period=month&explain=1", nil, http.StatusOK)["explain"])
	if !strings.HasPrefix(ex["start"].(string), "2026-11-01") {
		t.Fatalf("periodo: %s", jsonString(ex))
	}
	m := map[string]map[string]any{}
	for _, x := range list(ex["metrics"]) {
		m[obj(x)["key"].(string)] = obj(x)
	}
	counts := func(v any) string {
		var out []string
		for _, c := range list(v) {
			out = append(out, obj(c)["name"].(string)+"="+jsonString(obj(c)["count"]))
		}
		return strings.Join(out, ",")
	}
	f := m["deploy_frequency"]
	if num(f["counted"]) != 3 || counts(f["services"]) != "orders-api=2,stock-api=1" || counts(f["sources"]) != "release=3" || f["missing"] != nil {
		t.Fatalf("frequenza: %s", jsonString(f))
	}
	l := m["lead_time_days"]
	if num(l["counted"]) != 1 || num(l["total"]) != 3 || l["missing"] != "some_without_start" || counts(l["sources"]) != "check_run=1" {
		t.Fatalf("lead time: %s", jsonString(l))
	}
	if c := m["change_failure_rate"]; num(c["counted"]) != 0 || num(c["total"]) != 3 {
		t.Fatalf("fallimenti: %s", jsonString(c))
	}
	if r := m["mttr_hours"]; r["missing"] != "no_incidents" || num(r["total"]) != 0 {
		t.Fatalf("ripristino: %s", jsonString(r))
	}
	var envs []string
	for _, e := range list(ex["environments"]) {
		envs = append(envs, obj(e)["name"].(string)+"="+jsonString(obj(e)["deploys"]))
	}
	if strings.Join(envs, ",") != "pre=1,prod=3" {
		t.Fatalf("deploy per ambiente: %s", jsonString(ex["environments"]))
	}

	// Per servizio: solo i suoi deploy, e il ripristino dice che si calcola sulle applicazioni.
	admin.do("POST", "/api/v1/devsecops/dora/recompute", nil, http.StatusOK)
	var stockID string
	for _, s := range list(admin.do("GET", "/api/v1/devsecops/dora?period=month&compare=service", nil, http.StatusOK)["subjects"]) {
		if obj(s)["name"] == "stock-api" {
			stockID = obj(s)["id"].(string)
		}
	}
	if stockID == "" {
		t.Fatal("stock-api non è tra i servizi delle metriche")
	}
	ex = obj(admin.do("GET", "/api/v1/devsecops/dora?period=month&scope=service&explain=1&subject="+stockID, nil, http.StatusOK)["explain"])
	if f := obj(list(ex["metrics"])[0]); num(f["counted"]) != 1 {
		t.Fatalf("frequenza di stock-api: %s", jsonString(f))
	}
	if e := list(ex["environments"]); len(e) != 1 || num(obj(e[0])["deploys"]) != 1 {
		t.Fatalf("ambienti di stock-api: %s", jsonString(e))
	}
}
