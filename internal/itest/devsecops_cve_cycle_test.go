//go:build devtools

package itest

import (
	"context"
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
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Ciclo completo con orologio isolato, nessuna dipendenza dalla demo condivisa.
func TestVulnerabilitiesOperationalCycle(t *testing.T) {
	d := needDB(t)
	slug := "ciclocve-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(context.Background(), d, tenant.CreateInput{Slug: slug, Name: slug, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dso := devsecops.Register(eng, nil)
	dso.UseApprovals(ap)
	start := time.Date(2026, 3, 28, 7, 0, 0, 0, time.UTC)
	var clock atomic.Int64
	now := func() time.Time { return start.Add(time.Duration(clock.Load()) * time.Minute) }
	dso.Now = now
	apiSrv := api.New(api.Options{DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng), Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})), Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir()})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nBOT;Bottega;alta\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write", "devsecops.gate"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"], body["service"] = "regia.devsecops/v1", map[string]any{"name": "bottega-api", "application": "BOT", "repository": "prova/bottega-api", "provider": "gitlab"}
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	const base = "/api/v1/devsecops"
	const v = base + "/vuln"
	const cve, waived = "CVE-2026-89881", "CVE-2026-89882"
	deploy := func(env, version string) {
		t.Helper()
		push("deployments", map[string]any{"environment": env, "version": version, "status": "succeeded", "source": "gitops", "external_ref": env + version + now().Format("150405"), "at": now().Format(time.RFC3339)})
	}
	report := func(version, source string, at time.Time, keys ...string) {
		t.Helper()
		vs := []any{}
		for _, key := range keys {
			vs = append(vs, map[string]any{"id": key, "severity": "critical", "package": "esempio", "version": "1.0", "layer": "app"})
		}
		push("vuln-reports", map[string]any{"version": version, "scanner": source, "scanned_at": at.Format(time.RFC3339), "vulnerabilities": vs})
	}
	snapshot := func() map[string]any {
		t.Helper()
		return obj(admin.do("GET", base+"/interventions", nil, http.StatusOK)["operations"])
	}
	check := func(id, stage string, prod, exposed, evidence float64) map[string]any {
		t.Helper()
		state := snapshot()
		for _, raw := range list(state["cases"]) {
			c := obj(raw)
			if c["cve"] != id {
				continue
			}
			if c["stage"] != stage || c["production"] != prod || c["exposed"] != exposed || c["evidence"] != evidence {
				t.Fatalf("stato inatteso al minuto %d per %s: %s", clock.Load(), id, jsonString(c))
			}
			return c
		}
		t.Fatalf("manca %s: %s", id, jsonString(state))
		return nil
	}

	// Due produzioni e un collaudo. La prima analisi tardiva di una vecchia
	// versione non può garantire la copertura di quella in esercizio.
	deploy("prod", "1.0.0")
	deploy("production", "1.0.0")
	deploy("pre", "2.0.0")
	if installs := list(snapshot()["installs"]); len(installs) != 3 || obj(installs[0])["has_source"] != false {
		t.Fatalf("installazioni senza fonte: %s", jsonString(installs))
	}
	report("1.0.0", "scanner-a", now(), cve, waived)
	finding := check(cve, "open", 2, 2, 2)
	waivedID := check(waived, "open", 2, 2, 2)["id"]
	if x := list(snapshot()["installs"]); len(x) != 3 || obj(x[2])["has_source"] != true || len(list(obj(x[2])["reports"])) != 0 {
		t.Fatalf("versione del collaudo ancora senza prova: %s", jsonString(x))
	}

	// La deroga richiede una decisione indipendente, mantiene l'esposizione
	// visibile e non entra nel denominatore delle chiuse.
	if _, err := tenant.AddMember(context.Background(), d, tenant.MemberInput{TenantSlug: slug, Email: "lead@" + slug + ".test", Name: "lead", Password: testPassword, Roles: []string{"editor"}}); err != nil {
		t.Fatal(err)
	}
	lead := login(t, srv.URL, "lead@"+slug+".test", testPassword)
	rules := []any{map[string]any{"when": map[string]any{"risk_lte": 4}, "steps": []any{map[string]any{"approvers": []any{map[string]any{"member": lead.member}}}}}}
	admin.do("PUT", v+"/config/exception-policy", map[string]any{"rules": rules}, http.StatusOK)
	until := now().Add(14 * 24 * time.Hour).Format(time.DateOnly)
	reply := admin.do("POST", v+"/exceptions", map[string]any{"ids": []any{waivedID}, "reason": "Prova di un controllo compensativo", "until": until}, http.StatusCreated)
	app := obj(list(reply["items"])[0])["application_key"].(string)
	step := ""
	for _, a := range list(admin.do("GET", "/api/v1/elements/"+app, nil, http.StatusOK)["approvals"]) {
		for _, s := range list(obj(a)["steps"]) {
			if obj(s)["decision"] == "pending" {
				step = obj(s)["id"].(string)
			}
		}
	}
	if step == "" {
		t.Fatal("manca il passo di approvazione")
	}
	lead.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "Prova per due settimane"}, http.StatusNoContent)
	if c := check(waived, "exception", 2, 2, 2); c["exception_until"] != until {
		t.Fatalf("termine della deroga: %v", c)
	}

	// Apertura dopo 36 ore, versione corretta soltanto in collaudo.
	clock.Store(36 * 60)
	report("2.0.0", "scanner-a", now())
	check(cve, "open", 2, 2, 2)
	detail := admin.do("GET", v+"/cves/"+cve, nil, http.StatusOK)
	ref := obj(obj(detail["campaign_references"])["esempio"])
	utc := func(value any) string {
		t.Helper()
		x, err := time.Parse(time.RFC3339, value.(string))
		if err != nil {
			t.Fatal(err)
		}
		return x.UTC().Format(time.RFC3339)
	}
	due := start.Add(48 * time.Hour).Format(time.RFC3339)
	if utc(ref["due_at"]) != due || utc(ref["at"]) != start.Format(time.RFC3339) || ref["rule"] != "sample48" || len(list(obj(list(detail["items"])[0])["where"])) != 2 {
		t.Fatalf("anteprima scadenza e ambienti: %s", jsonString(detail))
	}
	campaign := admin.do("POST", v+"/campaigns", map[string]any{"cve": cve, "package": "esempio"}, http.StatusCreated)
	if utc(campaign["due_at"]) != due || utc(campaign["initial_due_at"]) != due {
		t.Fatalf("scadenza di prima apertura: %s", jsonString(campaign))
	}
	path := v + "/campaigns/" + campaign["id"].(string)
	for _, m := range []int64{47*60 + 59, 48 * 60, 48*60 + 1} {
		clock.Store(m)
		item := admin.do("GET", path, nil, http.StatusOK)
		if item["overdue"] != (m > 48*60) {
			t.Fatalf("ritardo al minuto %d: %s", m, jsonString(item))
		}
	}
	later := now().Add(24 * time.Hour).Format(time.RFC3339)
	item := admin.do("PATCH", path, map[string]any{"due_at": later}, http.StatusOK)
	if utc(item["due_at"]) != later || utc(item["initial_due_at"]) != due || utc(item["reference_due_at"]) != due {
		t.Fatalf("ripianificazione: %s", jsonString(item))
	}

	// Una sede senza il report della fonte originaria non può chiudere il
	// caso. Il ritorno alla versione vulnerabile lo riapre senza azzerare T0.
	push("deployments", map[string]any{"environment": "prod", "version": "2.0.0", "status": "running", "source": "gitops", "external_ref": "pending", "at": now().Add(-time.Second).Format(time.RFC3339)})
	check(cve, "open", 2, 2, 2)
	deploy("prod", "2.0.0")
	check(cve, "open", 2, 1, 2)
	deploy("production", "3.0.0")
	report("3.0.0", "scanner-b", now())
	check(cve, "open", 2, 0, 1)
	report("3.0.0", "scanner-a", now())
	check(cve, "closed", 2, 0, 2)
	if p := obj(admin.do("GET", v+"/dashboard", nil, http.StatusOK)["phases"]); p["critical"] != float64(1) || p["critical_within_48h"] != float64(0) {
		t.Fatalf("48 ore e 1 minuto non vanno arrotondate: %s", jsonString(p))
	}
	clock.Store(60 * 60)
	deploy("prod", "1.0.0")
	reopened := check(cve, "open", 2, 1, 2)
	if reopened["id"] != finding["id"] || reopened["first_seen"] != finding["first_seen"] || reopened["due_at"] != finding["due_at"] {
		t.Fatalf("riapertura con scadenza diversa: %s", jsonString(reopened))
	}
	clock.Store(9 * 24 * 60)
	check(cve, "open", 2, 1, 1)

	id := reopened["id"].(string)
	service := obj(list(snapshot()["installs"])[0])["service_id"].(string)
	rows := list(admin.do("GET", base+"/env-matrix/exposure?service="+service, nil, 200)["items"])
	if len(rows) < 2 {
		t.Fatalf("ambienti residui %v", rows)
	}
	found := false
	for _, row := range rows {
		if obj(row)["environment"] == "prod" && strings.Contains(jsonString(row), cve) {
			found = true
		}
	}
	if !found {
		t.Fatalf("esposizione residua %v", rows)
	}
	native := admin.do("GET", base+"/artifact-evidence?service="+service+"&version=1.0.0", nil, 200)
	if obj(native["summary"])["valid"].(float64) < 2 {
		t.Fatalf("mancano scansione e consegna %v", native)
	}
	url := v + "/items/" + id + "/handoff"
	handoff := map[string]any{"owner": admin.member, "backup": admin.member, "next": "Concordare la nuova finestra", "ticket": "SUP-001", "change": "EXT-101"}
	admin.do("PUT", url, handoff, 422)
	handoff["backup"] = lead.member
	admin.do("PUT", url, handoff, 204)
	admin.do("PUT", url, handoff, 422)
	h := obj(obj(admin.do("GET", v+"/cves/"+cve, nil, 200)["handoffs"])[id])
	if h["backup"] != lead.member || h["owner"] != admin.member || h["change"] != "EXT-101" || h["revision"] != float64(1) {
		t.Fatalf("incarico %v", h)
	}
	handoff["revision"] = 1
	handoff["previous"] = admin.member
	handoff["ticket"] = "https://example.test/ticket?key=secret"
	admin.do("PUT", url, handoff, 422)
	handoff["ticket"] = "SUP-002"
	admin.do("PUT", url, handoff, 204)

	// Il limite di validità della deroga è escluso, come quello del report.
	proof := base + "/artifact-evidence"
	fail := admin.do("POST", proof, map[string]any{"service": service, "version": "1.0.0", "kind": "api", "reference": "contract-7", "phase": "validation", "rule_version": "2", "specification": map[string]any{"info": map[string]string{"version": "1.0.0"}, "openapi": "3.1.0", "paths": map[string]any{}}}, 201)
	admin.do("POST", proof+"/exceptions", map[string]any{"proof": fail["id"], "owner": lead.member, "reason": "Prototipo da rivedere", "until": now().Add(time.Minute)}, 201)
	state := func(want string) {
		t.Helper()
		rows := list(admin.do("GET", proof+"?service="+service+"&version=1.0.0", nil, 200)["items"])
		for _, row := range rows {
			if obj(row)["id"] == fail["id"] && obj(row)["state"] == want && len(list(obj(row)["exceptions"])) == 1 {
				return
			}
		}
		t.Fatalf("stato %s o traccia deroga assente %v", want, rows)
	}
	state("waived")
	clock.Add(1)
	state("blocked")
}
