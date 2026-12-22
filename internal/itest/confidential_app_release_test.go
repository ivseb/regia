//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// confRelease raccoglie ciò che la prova semina per l'applicazione «Magazzino»: un rilascio della pipeline,
// un piano con un elemento collegato a mano e il rilascio di un asset che la comprende.
type confRelease struct {
	e                                                       *dsoReleaseRegressionEnv
	magID, magKey, svcID, relID, planID, itemID, assetRelID string
	markers                                                 []string
}

const (
	confChange      = "CHG-9417"
	confAssetChange = "CHG-9500"
)

func confReleaseSeed(t *testing.T, e *dsoReleaseRegressionEnv) *confRelease {
	t.Helper()
	a := e.a
	c := &confRelease{e: e}
	for _, it := range a.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["code"] == "MAG" {
			c.magID, c.magKey = m["id"].(string), m["key"].(string)
		}
	}
	svc := map[string]any{"name": "mag-zeta-api", "repository": "shop/mag-zeta-api", "application": "MAG"}
	at := "2026-11-20T08:00:00Z"
	push := func(path string, body map[string]any) {
		body["format"] = "regia.devsecops/v1"
		if r := a.writeCli.doRaw("POST", path, body); r.status >= 300 {
			t.Fatalf("invio %s: %d %s", path, r.status, r.body)
		}
	}
	push("/api/v1/devsecops/services", map[string]any{"name": "mag-zeta-api", "repository": "shop/mag-zeta-api", "application": "MAG"})
	push("/api/v1/devsecops/releases", map[string]any{"service": svc, "version": "9.41.7", "environment": "prod", "change_number": confChange, "at": at})
	push("/api/v1/devsecops/deployments", map[string]any{"service": svc, "version": "9.41.7", "environment": "prod", "status": "succeeded", "at": at, "external_ref": "d941"})
	plan := a.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "9.52.3", "application": "MAG", "planned_for": "2026-12-10"}, http.StatusCreated)
	c.planID = plan["plan"].(map[string]any)["id"].(string)
	item := a.rm.do("POST", "/api/v1/devsecops/releases/"+c.planID+"/items", map[string]any{"element": a.stories[0], "reason": "serve"}, http.StatusCreated)
	c.itemID = item["items"].([]any)[0].(map[string]any)["manual"].(map[string]any)["id"].(string)
	asset := a.rm.do("POST", "/api/v1/devsecops/asset-releases", map[string]any{"asset": a.assetKey, "change": confAssetChange, "planned_for": "2026-12-11",
		"items": []any{map[string]any{"application": "MAG", "version": "9.60.0"}}}, http.StatusCreated)
	c.assetRelID = asset["id"].(string)
	one := func(q string) string {
		var s string
		if err := e.d.Owner.QueryRow(context.Background(), q, a.tenantID).Scan(&s); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return s
	}
	c.svcID = one("select id::text from services where tenant_id = $1 and name = 'mag-zeta-api'")
	c.relID = one("select id::text from releases where tenant_id = $1 and version = '9.41.7' limit 1")
	c.markers = []string{"Magazzino", "mag-zeta-api", "9.41.7", "9.52.3", "9.60.0", confChange, confAssetChange, c.planID, c.magID, c.svcID, c.relID, c.assetRelID}
	return c
}

// leaks elenca i segni dell'applicazione nel corpo della risposta.
func (c *confRelease) leaks(body string, markers []string) []string {
	var out []string
	for _, m := range markers {
		if strings.Contains(body, m) {
			out = append(out, m)
		}
	}
	return out
}

// Le rotte di lettura dei rilasci: chi non vede l'applicazione riservata non trova né il rilascio, né il piano, né il
// change, né l'asset che la comprende; chi è fra i membri vede tutto come prima.
func confReleaseReads(t *testing.T, c *confRelease) {
	a := c.e.a
	const base = "/api/v1/devsecops"
	reads := []struct {
		path string
		// gone: la scheda per chi non vede risponde 404; seen: ciò che chi vede trova.
		gone bool
		seen string
		// own: la risposta è dell'asset (visibile a tutti), non dell'applicazione: si cercano solo i segni di lei.
		own bool
	}{
		{base + "/releases", false, "9.52.3", false},
		{base + "/releases?status=planned", false, "9.52.3", false},
		{base + "/releases/" + c.planID, true, "9.52.3", false},
		{base + "/releases/" + c.relID, true, "9.41.7", false},
		{base + "/release-board", false, "9.52.3", false},
		{base + "/changes/" + confChange + "/certification", true, "9.41.7", false},
		{base + "/changes/" + confAssetChange + "/certification", true, "9.60.0", false},
		{"/api/v1/changes/calendar?from=2026-12-01&to=2026-12-31", false, "9.52.3", false},
		{base + "/artifact-evidence?service=" + c.svcID + "&version=9.41.7", true, "9.41.7", false},
		{base + "/asset-releases/form?asset=" + a.assetKey, false, "Magazzino", false},
		{base + "/asset-releases/form?id=" + c.assetRelID, false, "9.60.0", true},
		{base + "/promotion?application=MAG", false, "", false},
		{base + "/scope", false, "9.52.3", false},
	}
	for name, who := range map[string]*user{"responsabile fuori dalla riservatezza": a.dso, "lettore": a.viewer} {
		for _, r := range reads {
			res := who.doRaw("GET", r.path, nil)
			markers := c.markers
			if r.own {
				markers = []string{"Magazzino", "mag-zeta-api", "9.60.0", c.magID, c.svcID}
			}
			if l := c.leaks(res.body, markers); len(l) > 0 {
				t.Errorf("%s: %s lascia vedere %v: %s", name, r.path, l, res.body)
			}
			if r.gone && who == a.dso && res.status != http.StatusNotFound {
				t.Errorf("%s: %s risponde %d, atteso 404", name, r.path, res.status)
			}
		}
	}
	for _, r := range reads {
		if res := a.rm.doRaw("GET", r.path, nil); res.status != http.StatusOK || !strings.Contains(res.body, r.seen) {
			t.Errorf("membro: %s risponde %d senza %q", r.path, res.status, r.seen)
		}
	}
}

// Le rotte di scrittura che hanno per bersaglio l'applicazione riservata rispondono 404 a chi non la vede, senza
// cambiare nessun dato.
func confReleaseWrites(t *testing.T, c *confRelease) {
	a := c.e.a
	const base = "/api/v1/devsecops"
	tables := []string{"release_plans", "release_manual_items", "releases", "asset_releases", "release_certifications", "changes", "release_changes", "deployments"}
	before := c.e.tableDump(a, tables...)
	reason := map[string]any{"reason": "non serve"}
	writes := []struct {
		method, path string
		body         map[string]any
		want         int
	}{
		{"POST", base + "/release-plans", map[string]any{"version": "9.70.0", "application": "MAG"}, http.StatusNotFound},
		{"PUT", base + "/release-plans/" + c.planID, map[string]any{"version": "9.52.4"}, http.StatusNotFound},
		{"POST", base + "/release-plans/" + c.planID + "/cancel", reason, http.StatusNotFound},
		{"POST", base + "/release-plans/" + c.planID + "/declare", map[string]any{"reason": "uscito"}, http.StatusNotFound},
		{"PUT", base + "/releases/" + c.relID + "/change", map[string]any{"change": "CHG-9999"}, http.StatusNotFound},
		{"POST", base + "/releases/" + c.relID + "/void", reason, http.StatusNotFound},
		{"POST", base + "/releases/" + c.planID + "/items", map[string]any{"element": a.stories[1], "reason": "serve"}, http.StatusNotFound},
		{"POST", base + "/releases/" + c.relID + "/items", map[string]any{"element": a.stories[1], "reason": "serve"}, http.StatusNotFound},
		{"POST", base + "/release-items/" + c.itemID + "/remove", reason, http.StatusNotFound},
		{"POST", base + "/releases/" + c.relID + "/certify", nil, http.StatusNotFound},
		{"POST", base + "/changes/" + confChange + "/certification", nil, http.StatusNotFound},
		{"POST", base + "/asset-releases/" + c.assetRelID + "/cancel", reason, http.StatusNotFound},
		// «Magazzino» non fa parte dell'asset per chi non lo vede.
		{"POST", base + "/asset-releases", map[string]any{"asset": a.assetKey, "change": "CHG-9501", "items": []any{map[string]any{"application": "MAG", "version": "9.80.0"}}}, http.StatusUnprocessableEntity},
	}
	for _, w := range writes {
		if res := a.dso.doRaw(w.method, w.path, w.body); res.status != w.want {
			t.Errorf("%s %s: %d, atteso %d (%s)", w.method, w.path, res.status, w.want, res.body)
		}
	}
	if after := c.e.tableDump(a, tables...); after != before {
		t.Fatalf("le chiamate respinte hanno cambiato dei dati:\n%s\n%s", before, after)
	}
}

// Chi è fra i membri della riservatezza lavora come prima.
func confReleaseMember(t *testing.T, c *confRelease) {
	a := c.e.a
	const base = "/api/v1/devsecops"
	a.rm.do("PUT", base+"/release-plans/"+c.planID, map[string]any{"version": "9.52.4"}, http.StatusOK)
	a.rm.do("POST", base+"/releases/"+c.planID+"/items", map[string]any{"element": a.stories[1], "reason": "serve"}, http.StatusCreated)
	a.rm.do("POST", base+"/release-items/"+c.itemID+"/remove", map[string]any{"reason": "non serve"}, http.StatusOK)
	a.rm.do("POST", base+"/release-plans", map[string]any{"version": "9.70.0", "application": "MAG"}, http.StatusCreated)
	a.rm.do("POST", base+"/changes/"+confChange+"/certification", nil, http.StatusCreated)
	a.rm.do("POST", base+"/release-plans/"+c.planID+"/cancel", map[string]any{"reason": "non serve"}, http.StatusOK)
}

func TestConfidentialApplicationReleases(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	c := confReleaseSeed(t, e)
	a := e.a
	// Prima della riservatezza il responsabile DevSecOps vede il piano: la prova dimostra che poi sparisce.
	if l := jsonString(a.dso.do("GET", "/api/v1/devsecops/releases?status=planned", nil, http.StatusOK)["items"]); !strings.Contains(l, c.planID) {
		t.Fatalf("il piano non è nell'elenco: %s", l)
	}
	a.admin.do("PUT", "/api/v1/elements/"+c.magID+"/confidential", map[string]any{"on": true, "members": []string{a.rm.member}}, http.StatusOK)
	a.dso.do("GET", "/api/v1/elements/"+c.magID, nil, http.StatusNotFound)
	confReleaseReads(t, c)
	confReleaseWrites(t, c)
	confReleaseMember(t, c)
}
