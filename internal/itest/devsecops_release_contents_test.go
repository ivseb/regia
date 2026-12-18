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
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// «Cosa è stato rilasciato»: la pagina di un rilascio mostra i commit fra il rilascio precedente
// e questo anche senza chiavi di elementi, le CVE chiuse e introdotte e i pacchetti cambiati;
// dove il dato manca lo dice con un motivo.
func TestDevsecopsRilascioCosa(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "rcs-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Cosa rilasciato", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}})
	if err != nil {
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
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"PAG;Pagamenti;alta;no;pubblici;;Commercio elettronico\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	pay := map[string]any{"name": "payments-api", "application": "PAG"}
	other := map[string]any{"name": "other-api", "application": "PAG"}
	day := func(n int) time.Time { return time.Now().UTC().AddDate(0, 0, -n).Truncate(time.Second) }
	vuln := func(id, sev, pkg string) map[string]any {
		return map[string]any{"id": id, "severity": sev, "package": pkg, "version": "1.0.0", "layer": "app"}
	}
	report := func(version string, at time.Time, vs ...any) {
		push("vuln-reports", map[string]any{"service": pay, "version": version, "scanner": "grype", "scanned_at": at.Format(time.RFC3339), "vulnerabilities": vs})
	}
	sbom := func(version string, comps ...any) {
		push("sboms", map[string]any{"service": pay, "version": version, "document": map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.5", "components": comps}})
	}
	lib := func(name, ver string) map[string]any {
		return map[string]any{"type": "library", "name": name, "version": ver, "purl": "pkg:npm/" + name + "@" + ver}
	}

	push("releases", map[string]any{"service": pay, "version": "1.0.0", "environment": "prod", "at": day(10).Format(time.RFC3339)})
	push("releases", map[string]any{"service": pay, "version": "1.1.0", "environment": "prod", "at": day(3).Format(time.RFC3339)})
	push("releases", map[string]any{"service": other, "version": "0.1.0", "environment": "prod", "at": day(3).Format(time.RFC3339)})
	report("1.0.0", day(9), vuln("CVE-2026-72001", "critical", "lodash"), vuln("CVE-2026-72002", "high", "express"))
	report("1.1.0", day(2), vuln("CVE-2026-72002", "high", "express"), vuln("CVE-2026-72003", "medium", "axios"))
	sbom("1.0.0", lib("lodash", "4.17.20"), lib("left-pad", "1.0.0"), lib("express", "4.18.0"))
	sbom("1.1.0", lib("lodash", "4.17.21"), lib("axios", "1.6.0"), lib("express", "4.18.0"))

	// Commit senza alcuna chiave di elemento, come li legge il connettore.
	actor := engine.Actor{MemberID: admin.member, Permissions: []string{"*"}}
	sha := func(c byte) string { return strings.Repeat(string(c), 40) }
	commit := func(c byte, msg string, n int) contract.Commit {
		return contract.Commit{SHA: sha(c), Message: msg + "\n\ncorpo lungo", At: day(n), Author: "ana", URL: "https://git.example.test/c/" + sha(c)}
	}
	ingestLog := func(commits ...contract.Commit) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			_, err := dso.IngestCommitLog(ctx, tx, actor, contract.Service{Name: "payments-api"}, commits)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	releaseID := func(svc, version string) string {
		t.Helper()
		for _, it := range list(admin.do("GET", "/api/v1/devsecops/releases?environment=prod", nil, http.StatusOK)["items"]) {
			if r := obj(it); r["version"] == version && r["service"] == svc {
				return r["id"].(string)
			}
		}
		t.Fatalf("rilascio %s %s non trovato", svc, version)
		return ""
	}
	changes := func(svc, version string) map[string]any {
		t.Helper()
		return obj(admin.do("GET", "/api/v1/devsecops/releases/"+releaseID(svc, version), nil, http.StatusOK)["changes"])
	}

	// Prima che i commit siano letti: lo dice, non è «0 commit».
	if lg := obj(changes("payments-api", "1.1.0")["log"]); lg["available"] != false || lg["reason"] != "no_log" {
		t.Fatalf("senza registro: %s", jsonString(lg))
	}

	ingestLog(commit('a', "Prima del rilascio", 12), commit('b', "Aggiunge i filtri", 8), commit('c', "Corregge il totale", 5), commit('d', "Dopo il rilascio", 1))
	ingestLog(commit('c', "Corregge il totale", 5)) // idempotente

	ch := changes("payments-api", "1.1.0")
	lg := obj(ch["log"])
	cs := list(lg["commits"])
	if lg["available"] != true || num(lg["total"]) != 2 || len(cs) != 2 || lg["partial"] != false {
		t.Fatalf("commit del 1.1.0: %s", jsonString(lg))
	}
	if c := obj(cs[0]); c["title"] != "Corregge il totale" || c["author"] != "ana" || c["sha"] != sha('c') || !strings.HasPrefix(c["url"].(string), "https://") {
		t.Fatalf("primo commit: %s", jsonString(c))
	}
	if obj(cs[1])["title"] != "Aggiunge i filtri" {
		t.Fatalf("secondo commit: %s", jsonString(cs[1]))
	}
	if ch["previous_version"] != "1.0.0" {
		t.Fatalf("versione precedente: %s", jsonString(ch))
	}

	cve := obj(ch["cve"])
	intro, closed := list(cve["introduced"]), list(cve["closed"])
	if cve["available"] != true || len(intro) != 1 || obj(intro[0])["cve"] != "CVE-2026-72003" || len(closed) != 1 || obj(closed[0])["cve"] != "CVE-2026-72001" || num(cve["unchanged"]) != 1 {
		t.Fatalf("CVE: %s", jsonString(cve))
	}
	sb := obj(ch["sbom"])
	added, removed, changed := list(sb["added"]), list(sb["removed"]), list(sb["changed"])
	if sb["available"] != true || len(added) != 1 || obj(added[0])["name"] != "axios" || len(removed) != 1 || obj(removed[0])["name"] != "left-pad" ||
		len(changed) != 1 || obj(changed[0])["name"] != "lodash" || obj(changed[0])["from"] != "4.17.20" || obj(changed[0])["to"] != "4.17.21" {
		t.Fatalf("SBOM: %s", jsonString(sb))
	}

	// Il primo rilascio non ha un precedente: i commit fino a lui ci sono ma il registro può non
	// essere completo; i confronti dicono perché mancano.
	first := changes("payments-api", "1.0.0")
	if l := obj(first["log"]); l["partial"] != true || num(l["total"]) != 1 {
		t.Fatalf("commit del 1.0.0: %s", jsonString(l))
	}
	if obj(first["cve"])["available"] != false || obj(first["cve"])["reason"] != "no_previous" || obj(first["sbom"])["reason"] != "no_previous" {
		t.Fatalf("primo rilascio: %s", jsonString(first))
	}

	// Senza analisi della versione precedente: confronto non disponibile, con il motivo.
	push("releases", map[string]any{"service": pay, "version": "1.2.0", "environment": "prod", "at": day(1).Format(time.RFC3339)})
	report("1.2.0", day(0))
	nx := changes("payments-api", "1.2.0")
	if obj(nx["cve"])["available"] != true {
		t.Fatalf("1.2.0 con analisi e precedente analizzata: %s", jsonString(nx["cve"]))
	}
	if sbm := obj(nx["sbom"]); sbm["available"] != false || sbm["reason"] != "no_current_sbom" {
		t.Fatalf("SBOM 1.2.0: %s", jsonString(sbm))
	}
	// L'elenco dei rilasci offre il filtro per applicazione e lo applica.
	all := admin.do("GET", "/api/v1/devsecops/releases", nil, http.StatusOK)
	apps := list(all["applications"])
	if len(apps) != 1 || obj(apps[0])["name"] != "Pagamenti" || obj(apps[0])["code"] != "PAG" {
		t.Fatalf("applicazioni del filtro: %s", jsonString(apps))
	}
	if n := len(list(admin.do("GET", "/api/v1/devsecops/releases?application="+obj(apps[0])["key"].(string), nil, http.StatusOK)["items"])); n != len(list(all["items"])) || n == 0 {
		t.Fatalf("filtro per applicazione: %d rilasci su %d", n, len(list(all["items"])))
	}
	if n := len(list(admin.do("GET", "/api/v1/devsecops/releases?application=NESSUNA", nil, http.StatusOK)["items"])); n != 0 {
		t.Fatalf("filtro per un'applicazione senza rilasci: %d", n)
	}
	// Servizio senza commit letti.
	if o := obj(changes("other-api", "0.1.0")["log"]); o["available"] != false || o["reason"] != "no_log" {
		t.Fatalf("other-api: %s", jsonString(o))
	}
}
