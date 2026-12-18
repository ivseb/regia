//go:build devtools

package itest

import (
	"context"
	"encoding/json"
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

// Gli eventi aggiunti al formato: rami e pull request, pipeline in corso, versioni candidate, installazioni in
// attesa e tolte, rilievi in SARIF. L'ordine d'arrivo non conta, mandare due volte non raddoppia, e di un segreto
// non si conserva mai il valore.
func TestDevsecopsEventiPipeline(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "eventi-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Eventi", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
	}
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
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nBOT;Bottega;alta\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	svc := map[string]any{"name": "bottega-api", "application": "BOT", "repository": "prova/bottega-api", "provider": "gitlab"}
	push := func(path string, want int, body map[string]any) map[string]any {
		t.Helper()
		body["format"], body["service"] = "regia.devsecops/v1", svc
		return bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, want)
	}
	// same: l'evento è giusto ma non cambia niente, perché ripetuto o più vecchio di quello che c'è.
	const ok, same, bad = http.StatusAccepted, http.StatusOK, http.StatusUnprocessableEntity
	// Il reinvio deve conservare l'istante dell'evento anche se fra le due
	// richieste cambia il secondo. Una nuova scanned_at identifica un'altra scansione.
	baseTime := time.Now().UTC()
	at := func(hours float64) string {
		return baseTime.Add(-time.Duration(hours * float64(time.Hour))).Format(time.RFC3339)
	}
	rows := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, s := range admin.do("GET", "/api/v1/devsecops/development", nil, http.StatusOK)["services"].([]any) {
			for _, b := range s.(map[string]any)["branches"].([]any) {
				out[b.(map[string]any)["ref"].(string)] = b.(map[string]any)
			}
		}
		return out
	}

	// Rami: un ramo con la pull request è una riga sola; un evento vecchio arrivato tardi non riapre niente.
	br := func(ref, kind, state string, hours float64, more map[string]any) map[string]any {
		b := map[string]any{"ref": ref, "kind": kind, "state": state, "at": at(hours)}
		for k, v := range more {
			b[k] = v
		}
		return b
	}
	const c1, c2 = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	push("branches", ok, map[string]any{"items": []any{br("main", "branch", "open", 5, map[string]any{"default": true, "commit": c1}), br("refs/heads/lavoro", "branch", "open", 4, nil)}})
	push("branches", ok, map[string]any{"items": []any{br("lavoro", "pull_request", "open", 3, map[string]any{"number": 7, "title": "Carrello", "target": "main", "commit": c2})}})
	r := rows()
	if len(r) != 2 || r["lavoro"]["kind"] != "pull_request" || r["lavoro"]["title"] != "Carrello" || r["main"]["default"] != true {
		t.Fatalf("rami: %s", jsonString(r))
	}
	push("branches", ok, map[string]any{"items": []any{br("lavoro", "pull_request", "merged", 1, nil)}})
	push("branches", same, map[string]any{"items": []any{br("lavoro", "pull_request", "open", 3, nil)}})
	if r = rows(); r["lavoro"] != nil {
		t.Fatalf("un evento vecchio ha riaperto il ramo: %s", jsonString(r["lavoro"]))
	}
	push("branches", ok, map[string]any{"items": []any{br("altro", "branch", "open", 2, nil)}})
	push("branches", ok, map[string]any{"complete": true, "items": []any{br("main", "branch", "open", 0.5, map[string]any{"default": true, "commit": c1})}})
	if r = rows(); len(r) != 1 {
		t.Fatalf("un elenco completo chiude chi manca: %s", jsonString(r))
	}
	push("branches", bad, map[string]any{"items": []any{map[string]any{"ref": "x", "kind": "branch", "state": "aperto", "at": at(1)}}})

	// Pipeline: in corso con la fase, poi conclusa. Mentre gira non c'è un verdetto.
	push("check-runs", ok, map[string]any{"commit": c1, "ref": "main", "run_id": "9", "status": "running", "at": at(0.3), "checks": []any{
		map[string]any{"name": "build", "stage": "Compila", "outcome": "passed"}, map[string]any{"name": "test", "stage": "Prove", "outcome": "running"}}})
	if p := rows()["main"]["pipeline"].(map[string]any); p["state"] != "running" || p["stage"] != "Prove" || p["step"].(float64) != 2 {
		t.Fatalf("pipeline in corso: %s", jsonString(p))
	}
	push("check-runs", ok, map[string]any{"commit": c1, "ref": "main", "run_id": "9", "verdict": "passed", "at": at(0.2), "checks": []any{
		map[string]any{"name": "build", "stage": "Compila", "outcome": "passed"}, map[string]any{"name": "test", "stage": "Prove", "outcome": "passed"}}})
	if p := rows()["main"]["pipeline"].(map[string]any); p["state"] != "passed" {
		t.Fatalf("pipeline conclusa: %s", jsonString(p))
	}

	// Versioni: candidata, approvata, pubblicata senza ripetere il change; poi in attesa, installata, tolta.
	groups := func() []any {
		return admin.do("GET", "/api/v1/devsecops/release-board", nil, http.StatusOK)["groups"].([]any)
	}
	push("releases", ok, map[string]any{"version": "1.1.0", "state": "candidate", "commit": c1, "change_number": "TMP-1", "change_title": "Carrello nuovo", "change_provisional": true, "at": at(20)})
	if g := groups(); len(g) != 1 || g[0].(map[string]any)["provisional"] != true {
		t.Fatalf("candidata: %s", jsonString(g))
	}
	push("releases", ok, map[string]any{"version": "1.1.0", "state": "approved", "change_number": "CHG-1", "change_aliases": []string{"TMP-1"}, "approved_by": "Comitato", "at": at(10)})
	push("deployments", ok, map[string]any{"environment": "prod", "version": "1.0.0", "status": "succeeded", "source": "gitops", "external_ref": "r1", "at": at(90)})
	push("releases", ok, map[string]any{"version": "1.1.0", "at": at(5)})
	g := groups()[0].(map[string]any)
	if len(groups()) != 1 || g["change"] != "CHG-1" || g["provisional"] != false || g["title"] != "Carrello nuovo" {
		t.Fatalf("pubblicata: %s", jsonString(g))
	}
	cell := func() map[string]any {
		c, _ := admin.do("GET", "/api/v1/devsecops/env-matrix", nil, http.StatusOK)["apps"].([]any)[0].(map[string]any)["services"].([]any)[0].(map[string]any)["cells"].(map[string]any)["prod"].(map[string]any)
		return c
	}
	push("deployments", ok, map[string]any{"environment": "prod", "version": "1.1.0", "status": "waiting", "source": "gitops", "external_ref": "r2", "at": at(4), "note": "Aspetta la finestra"})
	if c := cell(); c["version"] != "1.0.0" || c["waiting"].(map[string]any)["note"] != "Aspetta la finestra" {
		t.Fatalf("in attesa: %s", jsonString(c))
	}
	push("deployments", ok, map[string]any{"environment": "prod", "version": "1.1.0", "status": "succeeded", "source": "gitops", "external_ref": "r2", "at": at(1), "health": "degraded"})
	push("deployments", same, map[string]any{"environment": "prod", "version": "1.1.0", "status": "waiting", "source": "gitops", "external_ref": "r2", "at": at(4)})
	if c := cell(); c["version"] != "1.1.0" || c["waiting"] != nil || c["health"] != "degraded" {
		t.Fatalf("installata: %s", jsonString(c))
	}
	push("deployments", ok, map[string]any{"environment": "prova-7", "version": "1.2.0-pr7", "status": "succeeded", "temporary": true, "branch": "lavoro", "at": at(2)})
	m := admin.do("GET", "/api/v1/devsecops/env-matrix", nil, http.StatusOK)
	if tmp := m["temporary"].([]any); len(m["envs"].([]any)) != 1 || len(tmp) != 1 || tmp[0].(map[string]any)["forgotten"] != "branch" {
		t.Fatalf("ambiente temporaneo: %s", jsonString(m))
	}
	push("deployments", ok, map[string]any{"environment": "prova-7", "version": "1.2.0-pr7", "status": "removed", "at": at(0.1)})
	if tmp := admin.do("GET", "/api/v1/devsecops/env-matrix", nil, http.StatusOK)["temporary"].([]any); len(tmp) != 0 {
		t.Fatalf("ambiente spento: %s", jsonString(tmp))
	}
	push("deployments", bad, map[string]any{"environment": "prod", "version": "1.1.0", "status": "sospesa", "at": at(1)})

	// Rilievi in SARIF: si tengono regola, file e riga. Il valore del segreto non deve restare da nessuna parte.
	const secret = "valore-segretissimo-123"
	sarif := map[string]any{"version": "2.1.0", "runs": []any{map[string]any{"tool": map[string]any{"driver": map[string]any{"name": "gitleaks", "rules": []any{
		map[string]any{"id": "chiave-api", "shortDescription": map[string]any{"text": "Chiave scritta nel codice"}}}}},
		"results": []any{map[string]any{"ruleId": "chiave-api", "message": map[string]any{"text": "trovata " + secret},
			"locations": []any{map[string]any{"physicalLocation": map[string]any{"artifactLocation": map[string]any{"uri": "config/app.yml"},
				"region": map[string]any{"startLine": 12, "snippet": map[string]any{"text": "key: " + secret}}}}}}}}}}
	scan := func(hours float64, want int, report any) {
		t.Helper()
		push("findings", want, map[string]any{"category": "secret", "branch": "main", "commit": c1, "scanned_at": at(hours), "report": report})
	}
	scan(3, ok, sarif)
	scan(3, same, sarif)
	ivs := func() []map[string]any {
		out := []map[string]any{}
		for _, x := range admin.do("GET", "/api/v1/devsecops/interventions", nil, http.StatusOK)["items"].([]any) {
			out = append(out, x.(map[string]any))
		}
		return out
	}
	if l := ivs(); len(l) != 1 || l[0]["kind"] != "secret" || l[0]["file"] != "config/app.yml" || l[0]["line"].(float64) != 12 {
		t.Fatalf("rilievo: %s", jsonString(l))
	}
	var leaks int
	if err := d.Owner.QueryRow(ctx, `select (select count(*) from findings f where f::text like $1) + (select count(*) from code_scans c where c::text like $1)`, "%"+secret+"%").Scan(&leaks); err != nil || leaks != 0 {
		t.Fatalf("il valore del segreto è rimasto nel database (%d, %v)", leaks, err)
	}
	// I numeri delle librerie non contano i rilievi del codice.
	if n := len(admin.do("GET", "/api/v1/devsecops/vuln/items", nil, http.StatusOK)["items"].([]any)); n != 0 {
		t.Fatalf("i rilievi del codice finiscono tra le librerie: %d", n)
	}
	var empty any
	_ = json.Unmarshal([]byte(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"gitleaks"}},"results":[]}]}`), &empty)
	scan(1, ok, empty)
	scan(2, same, sarif) // arrivato tardi
	if l := ivs(); len(l) != 0 {
		t.Fatalf("segreto tolto: %s", jsonString(l))
	}
	push("findings", bad, map[string]any{"category": "altro", "branch": "main", "findings": []any{}})

	// Il percorso dichiarato.
	push("lifecycles", ok, map[string]any{"stages": []any{map[string]any{"name": "main", "kind": "branch", "ref": "main"}, map[string]any{"name": "Comitato", "kind": "approval"},
		map[string]any{"name": "Produzione", "kind": "environment", "ref": "prod"}}})
	j := admin.do("GET", "/api/v1/devsecops/journeys?application="+appRef(t, m, "Bottega"), nil, http.StatusOK)["items"].([]any)
	if x := j[0].(map[string]any); x["declared"] != true || len(x["stages"].([]any)) != 3 {
		t.Fatalf("percorso: %s", jsonString(j))
	}

	// Molte pipeline analizzano la versione e non dicono il ramo: il principale non è «mai analizzato».
	codes := func() string {
		out := []string{}
		for _, x := range admin.do("GET", "/api/v1/devsecops/decisions", nil, http.StatusOK)["items"].([]any) {
			branch, _ := x.(map[string]any)["branch"].(string)
			out = append(out, x.(map[string]any)["code"].(string)+" "+branch)
		}
		return strings.Join(out, ",")
	}
	if v := rows()["main"]["vulns"].(map[string]any); v["analyzed"] != false || !strings.Contains(codes(), "never_scanned main") {
		t.Fatalf("prima di ogni analisi: %s, %s", jsonString(v), codes())
	}
	vulns := []any{map[string]any{"id": "CVE-2099-0001", "severity": "high", "package": "libprova", "version": "1.0.0"}}
	push("vuln-reports", ok, map[string]any{"version": "0.9.0", "scanner": "grype", "scanned_at": at(0.15), "vulnerabilities": vulns})
	if v := rows()["main"]["vulns"].(map[string]any); v["analyzed"] != true || v["version"] != "0.9.0" || v["base"] != "" || v["high"].(float64) != 1 || strings.Contains(codes(), "never_scanned main") {
		t.Fatalf("analizzata solo la versione: %s, %s", jsonString(v), codes())
	}
	// Il commit nel nome della versione è quello del ramo: è l'analisi del ramo.
	push("vuln-reports", ok, map[string]any{"version": "git-" + c1[:7], "scanner": "grype", "scanned_at": at(0.1), "vulnerabilities": []any{}})
	if v := rows()["main"]["vulns"].(map[string]any); v["analyzed"] != true || v["version"] != "" || v["high"].(float64) != 0 {
		t.Fatalf("analizzato il commit del ramo: %s", jsonString(v))
	}

	// Una proposta su cui le prove non sono mai partite non è una proposta con le prove rotte.
	push("branches", ok, map[string]any{"items": []any{br("renovate/libprova-2", "pull_request", "open", 60, map[string]any{"number": 8, "title": "Aggiorna libprova", "target": "main", "origin": "bot"})}})
	if l := codes(); !strings.Contains(l, "never_ran") || strings.Contains(l, "blocked") {
		t.Fatalf("prove mai partite: %s", l)
	}
}
