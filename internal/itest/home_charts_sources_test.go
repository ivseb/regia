//go:build devtools

package itest

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"regia/internal/modules/projects"
	"regia/internal/platform/tenant"
)

func chartOf(u *user, query string) map[string]any {
	return u.do("GET", "/api/v1/charts/data?"+query, nil, http.StatusOK)
}

func chartKeys(d map[string]any) []string {
	out := []string{}
	for _, g := range d["groups"].([]any) {
		out = append(out, g.(map[string]any)["key"].(string))
	}
	return out
}

func chartLocks(d map[string]any, measure string) bool {
	l, _ := d["locked"].([]any)
	return slices.Contains(l, any(measure))
}

// hoursInCharts: un grafico sulle ore conta le stesse ore del report, con le stesse regole di chi vede che cosa. Dev ha
// registrato 840 minuti, 660 dei quali su un'attività stimata 480.
func hoursInCharts(t *testing.T, admin, lead, dev, colleague *user) {
	t.Helper()
	const hours = "source=hours&months=3&measure="
	for _, c := range []struct {
		who   *user
		scope string
		total float64
	}{{admin, "all", 840}, {lead, "team", 840}, {dev, "own", 840}, {colleague, "own", 0}} {
		for _, by := range []string{"request", "team", "person", "month"} {
			if d := chartOf(c.who, hours+"hours&by="+by); d["total"] != c.total || d["scope"] != c.scope {
				t.Errorf("hours by %s for %s: %v", by, c.scope, d)
			}
		}
	}
	d := chartOf(admin, hours+"estimate&by=request")
	if d["total"] != 137.5 || d["part"] != 660.0 || d["whole"] != 480.0 || d["count"] != 1.0 {
		t.Errorf("hours against the estimate: %v", d)
	}
	if d = chartOf(admin, hours+"cost&by=team"); d["count"] != 2.0 || chartLocks(d, "cost") {
		t.Errorf("cost for who reads it: %v", d)
	}
	// Il costo resta chiuso a chi non legge la finanza, anche aprendo un grafico condiviso.
	if d = chartOf(dev, hours+"cost&by=team"); d["count"] != 0.0 || d["total"] != 0.0 || !chartLocks(d, "cost") {
		t.Errorf("cost for who cannot read it: %v", d)
	}
	for _, bad := range []string{"source=hours&measure=hours&by=team", hours + "estimate&by=month", hours + "estimate&by=person"} {
		admin.do("GET", "/api/v1/charts/data?"+bad, nil, http.StatusUnprocessableEntity)
	}
}

// Un progetto riservato non entra nei grafici di chi non può aprirlo: né nel numero, né nell'elenco, né nei filtri.
func TestChartsOnProjectsCountOnlyWhatIsVisible(t *testing.T) {
	e := newSGEnv(t, "grafprog")
	if err := tenant.Provision(context.Background(), testDB, e.slug, []tenant.Provisioner{projects.Provision}); err != nil {
		t.Fatal(err)
	}
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	open := func(title string) string {
		return admin.do("POST", "/api/v1/projects", map[string]any{"title": title, "template": "mixed"}, http.StatusCreated)["id"].(string)
	}
	open("Magazzino di Verona")
	secret := open("Cessione del ramo")
	admin.do("PUT", "/api/v1/elements/"+secret+"/confidential", map[string]any{"on": true}, http.StatusOK)
	luca := e.member("luca", tenant.MemberInput{Roles: []string{"viewer"}})
	for _, by := range []string{"signal", "project", "program", "manager", "month"} {
		url := "source=projects&measure=count&by=" + by
		if all := chartOf(admin, url); all["total"] != 2.0 {
			t.Errorf("by %s: %v for admin", by, all)
		}
		if seen := chartOf(luca, url); seen["total"] != 1.0 || len(seen["items"].([]any)) != 1 || strings.Contains(jsonString(seen), "Cessione") {
			t.Errorf("by %s: a confidential project shows up: %v", by, seen)
		}
	}
	if d := chartOf(luca, "source=projects&measure=late&by=project"); d["count"] != 0.0 {
		t.Errorf("a project without an approved plan has no delay: %v", d)
	}
}

// I rilasci in produzione seguono la regola del tasso di fallimento, e quelli di un'applicazione riservata li vede solo
// chi può aprirla.
func TestChartsOnReleases(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	a := e.a
	now := time.Now().UTC()
	e.clock.Store(now.Unix())
	deploy := func(version, status string, ago time.Duration) {
		body := deployBody("negozio-api", a.appCode)
		body["version"], body["status"], body["at"], body["external_ref"] = version, status, now.Add(-ago).Format(time.RFC3339), "chart-"+version
		if r := a.writeCli.doRaw("POST", "/api/v1/devsecops/deployments", body); r.status >= 300 {
			t.Fatalf("deploy %s: %d %s", version, r.status, r.body)
		}
	}
	const all = "source=releases&months=3&measure="
	before := chartOf(a.rm, all+"count&by=month")["total"].(float64)
	deploy("4.0.0", "succeeded", 3*time.Hour)
	deploy("4.1.0", "failed", 2*time.Hour)

	d := chartOf(a.rm, all+"count&by=month")
	if d["total"] != before+2 || len(chartKeys(d)) != 3 {
		t.Fatalf("releases by month: %v", d)
	}
	d = chartOf(a.rm, all+"failed&by=application&filter="+a.appID)
	if d["part"] != 1.0 || d["whole"].(float64) < 2 || !strings.Contains(jsonString(d["items"].([]any)[0]), "4.1.0") {
		t.Fatalf("share of failures: %v", d)
	}
	if d = chartOf(a.rm, all+"count&by=outcome&pick=failed"); d["item_count"] != 1.0 {
		t.Fatalf("releases by outcome: %v", d)
	}
	a.admin.do("PUT", "/api/v1/elements/"+a.appID+"/confidential", map[string]any{"on": true, "members": []string{a.rm.member}}, http.StatusOK)
	for _, by := range []string{"month", "application", "team", "outcome"} {
		if s := jsonString(chartOf(a.viewer, all+"count&by="+by)); strings.Contains(s, "negozio-api") || strings.Contains(s, a.appID) {
			t.Errorf("by %s: a release of a confidential application shows up: %s", by, s)
		}
	}
	if d = chartOf(a.rm, all+"count&by=month"); d["total"] != before+2 {
		t.Errorf("who can open the application still counts them: %v", d)
	}
}
