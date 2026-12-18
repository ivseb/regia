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

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Il cruscotto: le vulnerabilità di ciò che gira, oggi, al rilascio e nel tempo, ambiente per ambiente; una versione
// mai analizzata non è a zero; l'ultimo punto dell'andamento è il numero di oggi; e i rami dicono dove girano.
func TestDevsecopsDashboard(t *testing.T) {
	d := needDB(t)
	slug := "cruscotto-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(context.Background(), d, tenant.CreateInput{Slug: slug, Name: "Cruscotto", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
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
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nBOT;Bottega;alta\nMAG;Magazzino;alta\n"}, http.StatusOK)
	apps := admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any)
	asset := admin.do("POST", "/api/v1/architecture/assets", map[string]any{"name": "Negozio"}, http.StatusCreated)
	for _, a := range apps {
		admin.do("POST", "/api/v1/architecture/assets/"+asset["id"].(string)+"/components", map[string]any{"application_id": a.(map[string]any)["id"], "relation": "composed_of"}, http.StatusNoContent)
	}
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(service, app, path string, body map[string]any) {
		t.Helper()
		body["format"], body["service"] = "regia.devsecops/v1", map[string]any{"name": service, "application": app, "repository": "prova/" + service, "provider": "gitlab"}
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	at := func(days float64) string {
		return time.Now().UTC().Add(-time.Duration(days * 24 * float64(time.Hour))).Format(time.RFC3339)
	}
	vuln := func(cve, sev, layer, fixed string) map[string]any {
		return map[string]any{"id": cve, "severity": sev, "package": "lib-" + cve, "version": "1.0", "layer": layer, "fixed_in": fixed}
	}
	a, b, c := vuln("CVE-2026-1001", "critical", "image", "1.1"), vuln("CVE-2026-1002", "high", "app", ""), vuln("CVE-2026-1003", "high", "app", "2.0")
	scan := func(service, app, version string, days float64, v ...any) {
		push(service, app, "vuln-reports", map[string]any{"version": version, "scanner": "grype", "scanned_at": at(days), "vulnerabilities": append([]any{}, v...)})
	}
	deploy := func(service, app, env, version string, days float64) {
		push(service, app, "deployments", map[string]any{"environment": env, "version": version, "status": "succeeded", "source": "gitops", "external_ref": env + version, "at": at(days)})
	}
	const sha1, sha2 = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"

	// In produzione la 1.0 da venti giorni: pulita al rilascio, poi escono due CVE. In collaudo la 1.1 ne chiude una.
	push("bottega-api", "BOT", "releases", map[string]any{"version": "1.0.0", "commit": sha1, "change_number": "CHG-7", "change_title": "Carrello", "approved_by": "Comitato", "at": at(20.1),
		"checks": []any{map[string]any{"name": "sonar", "mode": "block", "outcome": "failed"}}})
	deploy("bottega-api", "BOT", "prod", "1.0.0", 20)
	scan("bottega-api", "BOT", "1.0.0", 19.9)
	scan("bottega-api", "BOT", "1.0.0", 10, a)
	scan("bottega-api", "BOT", "1.0.0", 0.5, a, b)
	push("bottega-api", "BOT", "releases", map[string]any{"version": "1.1.0", "commit": sha2, "at": at(2.1)})
	deploy("bottega-api", "BOT", "collaudo", "1.1.0", 2)
	scan("bottega-api", "BOT", "1.1.0", 1, b, c)
	// Due analisi di prima dell'arrivo: la prima è vuota, e non è com'era la versione quando è stata installata.
	scan("bottega-api", "BOT", "1.1.0", 2.09)
	scan("bottega-api", "BOT", "1.1.0", 2.05, b, c)
	// L'altra applicazione dello stesso asset gira e nessuno l'ha mai analizzata.
	const sha4 = "4444444444444444444444444444444444444444"
	deploy("magazzino", "MAG", "prod", "3.0.0-4-g4444444", 5)
	push("magazzino", "MAG", "branches", map[string]any{"items": []any{map[string]any{"ref": "main", "kind": "branch", "state": "open", "default": true, "commit": sha4, "at": at(6)}}})
	// Il registro dei commit lo riempiono i connettori.
	if err := tenant.Apply(context.Background(), d, slug, func(tx pgx.Tx, member string) error {
		_, err := dso.IngestCommitLog(context.Background(), tx, engine.Actor{MemberID: member, Permissions: []string{"*"}}, contract.Service{Name: "magazzino"}, []contract.Commit{
			{SHA: sha4, Message: "Scaffali", At: time.Now().AddDate(0, 0, -6)}, {SHA: strings.Repeat("5", 40), Message: "Corsie", At: time.Now().AddDate(0, 0, -1)}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	push("bottega-api", "BOT", "branches", map[string]any{"items": []any{
		map[string]any{"ref": "main", "kind": "branch", "state": "open", "default": true, "commit": sha2, "at": at(2.2)},
		map[string]any{"ref": "lavoro", "kind": "branch", "state": "open", "commit": "3333333333333333333333333333333333333333", "at": at(1)}}})

	dash := func(q string) (map[string]any, map[string]map[string]any) {
		t.Helper()
		out := admin.do("GET", "/api/v1/devsecops/dashboard"+q, nil, http.StatusOK)
		by := map[string]map[string]any{}
		for _, x := range out["installs"].([]any) {
			m := x.(map[string]any)
			by[m["service"].(string)+" "+m["environment"].(string)] = m
		}
		return out, by
	}
	out, by := dash("")
	if len(by) != 3 || len(out["environments"].([]any)) != 2 || len(out["assets"].([]any)) != 1 {
		t.Fatalf("installazioni, ambienti, asset: %s", jsonString(out))
	}
	n := func(m any, k string) int { return int(m.(map[string]any)[k].(float64)) }
	p := by["bottega-api prod"]
	if td := p["today"]; n(td, "critical") != 1 || n(td, "high") != 1 || n(td, "fixable") != 1 || n(td.(map[string]any)["image"], "critical") != 1 || n(td.(map[string]any)["app"], "high") != 1 {
		t.Fatalf("oggi: %s", jsonString(p))
	}
	if r := p["at_release"]; n(r, "critical") != 0 || n(r, "high") != 0 || p["change"] != "CHG-7" || p["change_title"] != "Carrello" || p["checks"] != "failed" || p["old_scan"] != false || p["production"] != true {
		t.Fatalf("al rilascio: %s", jsonString(p))
	}
	if w := p["week"].(map[string]any); w["known"] != true || n(w, "critical") != 1 || n(w, "high") != 0 || w["blocking"] != true {
		t.Fatalf("una settimana fa: %s", jsonString(w))
	}
	series := p["series"].([]any)
	if len(series) != len(out["points"].([]any)) || series[0] != nil || jsonString(series[15]) != "[0,0]" || jsonString(series[25]) != "[1,0]" || jsonString(series[30]) != "[1,1]" {
		t.Fatalf("andamento: %s", jsonString(series))
	}
	if r := by["bottega-api collaudo"]["at_release"]; n(r, "critical") != 0 || n(r, "high") != 2 {
		t.Fatalf("all'arrivo in collaudo: %s", jsonString(r))
	}
	if v := by["bottega-api collaudo"]["versus"].(map[string]any); v["version"] != "1.0.0" || v["same"] != false || v["known"] != true || n(v, "added") != 1 || n(v, "fixed") != 1 {
		t.Fatalf("rispetto alla produzione: %s", jsonString(v))
	}
	if m := by["magazzino prod"]; m["today"] != nil || m["at_release"] != nil || m["scanned_at"] != nil || m["series"].([]any)[30] != nil || len(m["assets"].([]any)) != 1 {
		t.Fatalf("mai analizzata non vuol dire pulita: %s", jsonString(m))
	}
	if r := out["releases"].([]any); len(r) != 3 || r[1].(map[string]any)["version"] != "3.0.0-4-g4444444" || r[1].(map[string]any)["release_id"] != "" {
		t.Fatalf("arrivi, anche senza rilascio: %s", jsonString(r))
	}

	// I filtri e il periodo.
	if _, one := dash("?days=90&application=" + by["magazzino prod"]["application_ref"].(string)); len(one) != 1 {
		t.Fatalf("una applicazione: %v", one)
	}
	admin.do("GET", "/api/v1/devsecops/dashboard?days=12", nil, http.StatusUnprocessableEntity)
	admin.do("GET", "/api/v1/devsecops/dashboard?days=tanti", nil, http.StatusUnprocessableEntity)

	// Chi installa senza pubblicare: i commit di prima dell'installazione sono usciti, quelli di dopo no.
	mag := admin.do("GET", "/api/v1/devsecops/journeys?application="+by["magazzino prod"]["application_ref"].(string), nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["branches"].([]any)[0].(map[string]any)
	if n(mag, "unreleased") != 1 || mag["runs"].([]any)[0].(map[string]any)["exact"] != true {
		t.Fatalf("installata senza rilascio: %s", jsonString(mag))
	}
	push("bottega-api", "BOT", "deployments", map[string]any{"environment": "prova-lavoro", "version": "1.2.0-pr1", "status": "succeeded", "temporary": true, "branch": "lavoro", "at": at(0.1)})

	// I rami: il principale è in collaudo col suo ultimo commit e in produzione con una versione precedente.
	for _, x := range admin.do("GET", "/api/v1/devsecops/journeys?application="+p["application_ref"].(string), nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["branches"].([]any) {
		r := x.(map[string]any)
		runs := map[string]bool{}
		for _, y := range r["runs"].([]any) {
			runs[y.(map[string]any)["environment"].(string)] = y.(map[string]any)["exact"].(bool)
		}
		switch r["ref"] {
		case "main":
			if exact, ok := runs["collaudo"]; !ok || !exact || len(runs) != 2 || runs["prod"] || r["released"] != "1.1.0" {
				t.Fatalf("ramo principale: %s", jsonString(r))
			}
		case "lavoro":
			if _, ok := runs["prova-lavoro"]; !ok || len(runs) != 1 {
				t.Fatalf("ramo di lavoro: %s", jsonString(r))
			}
		}
	}
}
