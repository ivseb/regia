//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// confVulns raccoglie ciò che la prova semina per l'applicazione «Magazzino» (codice MAG) e per un'applicazione
// normale che condivide una delle due CVE.
type confVulns struct {
	e                                     *dsoReleaseRegressionEnv
	appID, svcID, findID, onlyFindID      string
	excID, vexID, manualID, fixID, campID string
	webFindID                             string
	assetKey, webSvc, sharedCVE, onlyCVE  string
}

// Segni dell'applicazione riservata: nome, servizio, versione, CVE presente solo lì, rilievo scritto a mano.
var confVulnsMarkers = []string{"Magazzino", "mag-zeta-api", "9.41.7", "CVE-2026-94171", "pentest-mag"}

// confVulnsTables sono le tabelle che una scrittura negata non deve toccare.
var confVulnsTables = []string{"findings", "vuln_events", "vuln_exceptions", "vuln_exception_findings", "vuln_statements",
	"vuln_campaigns", "fix_attempts", "fix_attempt_decisions", "cve_handoffs"}

func confVulnsSeed(t *testing.T, e *dsoReleaseRegressionEnv) *confVulns {
	t.Helper()
	a := e.a
	c := &confVulns{e: e, assetKey: a.assetKey, webSvc: "web-zeta-api", sharedCVE: "CVE-2026-94170", onlyCVE: "CVE-2026-94171"}
	at := "2026-11-20T08:00:00Z"
	push := func(path string, body map[string]any) {
		body["format"] = "regia.devsecops/v1"
		if r := a.writeCli.doRaw("POST", path, body); r.status >= 300 {
			t.Fatalf("invio %s: %d %s", path, r.status, r.body)
		}
	}
	mag := map[string]any{"name": "mag-zeta-api", "repository": "shop/mag-zeta-api", "application": "MAG"}
	web := map[string]any{"name": c.webSvc, "repository": "shop/web-zeta-api", "application": a.appCode}
	// push aggiunge «format» al corpo: i servizi si registrano con una copia, per non sporcare quelli citati dopo.
	push("/api/v1/devsecops/services", map[string]any{"name": "mag-zeta-api", "repository": "shop/mag-zeta-api", "application": "MAG"})
	push("/api/v1/devsecops/services", map[string]any{"name": c.webSvc, "repository": "shop/web-zeta-api", "application": a.appCode})
	push("/api/v1/devsecops/releases", map[string]any{"service": mag, "version": "9.41.7", "environment": "prod", "at": at})
	push("/api/v1/devsecops/deployments", map[string]any{"service": mag, "version": "9.41.7", "environment": "prod", "status": "succeeded", "at": at, "external_ref": "d941"})
	vuln := func(id string) map[string]any {
		return map[string]any{"id": id, "severity": "critical", "package": "zetalib", "version": "4.17.20"}
	}
	push("/api/v1/devsecops/vuln-reports", map[string]any{"service": mag, "version": "9.41.7", "scanner": "grype", "scanned_at": "2026-11-30T08:10:00Z",
		"vulnerabilities": []any{vuln(c.sharedCVE), vuln(c.onlyCVE)}})
	push("/api/v1/devsecops/vuln-reports", map[string]any{"service": web, "version": "1.0.0", "scanner": "grype", "scanned_at": "2026-11-30T08:10:00Z",
		"vulnerabilities": []any{vuln(c.sharedCVE)}})
	for _, it := range a.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["code"] == "MAG" {
			c.appID = m["id"].(string)
		}
	}
	c.svcID = c.one("select id::text from services where tenant_id = $1 and name = 'mag-zeta-api'")
	c.findID = c.one("select id::text from findings where tenant_id = $1 and cve = '" + c.sharedCVE + "' and service_id::text = '" + c.svcID + "'")
	c.onlyFindID = c.one("select id::text from findings where tenant_id = $1 and cve = '" + c.onlyCVE + "'")
	c.webFindID = c.one("select id::text from findings where tenant_id = $1 and cve = '" + c.sharedCVE + "' and service_id::text <> '" + c.svcID + "'")
	c.seedBeforeHiding(t)
	return c
}

func (c *confVulns) one(q string) string {
	c.e.t.Helper()
	var s string
	if err := c.e.d.Owner.QueryRow(context.Background(), q, c.e.a.tenantID).Scan(&s); err != nil {
		c.e.t.Fatal(q, err)
	}
	return s
}

// seedBeforeHiding crea, mentre l'applicazione è ancora visibile, i dati su cui poi si prova a scrivere:
// un'eccezione, una dichiarazione, un rilievo a mano, una correzione e una campagna.
func (c *confVulns) seedBeforeHiding(t *testing.T) {
	t.Helper()
	a := c.e.a
	rules := []any{map[string]any{"when": map[string]any{"risk_lte": 4}, "steps": []any{map[string]any{"approvers": []any{map[string]any{"member": a.approver.member}}}}}}
	a.admin.do("PUT", "/api/v1/devsecops/vuln/config/exception-policy", map[string]any{"rules": rules}, http.StatusOK)
	c.excID = a.dso.do("POST", "/api/v1/devsecops/vuln/exceptions", map[string]any{"ids": []string{c.findID}, "reason": "Accettato in attesa della patch", "until": "2027-02-01"}, http.StatusCreated)["items"].([]any)[0].(map[string]any)["id"].(string)
	c.vexID = a.dso.do("POST", "/api/v1/devsecops/vuln/statements", map[string]any{"cve": c.onlyCVE, "application": c.appID, "status": "affected", "note": "Verificato", "until": "2027-02-01"}, http.StatusCreated)["statement"].(map[string]any)["id"].(string)
	c.manualID = a.admin.do("POST", "/api/v1/devsecops/vuln/manual", map[string]any{"application": "MAG", "kind": "pentest", "title": "pentest-mag: injection", "severity": "high"}, http.StatusCreated)["id"].(string)
	// La correzione si semina per SQL: il suo percorso normale passa dagli invii delle pipeline.
	ctx := context.Background()
	if _, err := c.e.d.Owner.Exec(ctx, `insert into fix_attempts (tenant_id, id, number, service_id, application_element_id, ref, status, first_at, updated_at)
		values ($1, gen_random_uuid(), 1, $2::uuid, $3::uuid, 'fix/mag-zeta', 'proposed', now(), now())`, a.tenantID, c.svcID, c.appID); err != nil {
		t.Fatal(err)
	}
	c.fixID = c.one("select id::text from fix_attempts where tenant_id = $1 and ref = 'fix/mag-zeta'")
	if _, err := c.e.d.Owner.Exec(ctx, `insert into fix_attempt_findings (tenant_id, attempt_id, finding_id) values ($1, $2::uuid, $3::uuid)`, a.tenantID, c.fixID, c.onlyFindID); err != nil {
		t.Fatal(err)
	}
	c.campID = a.dso.do("POST", "/api/v1/devsecops/vuln/campaigns", map[string]any{"title": "Campagna zeta", "cve": c.onlyCVE}, http.StatusCreated)["id"].(string)
}

func (c *confVulns) hide(t *testing.T) {
	t.Helper()
	a := c.e.a
	a.admin.do("PUT", "/api/v1/elements/"+c.appID+"/confidential", map[string]any{"on": true, "members": []string{a.rm.member, a.dso2.member}}, http.StatusOK)
	a.dso.do("GET", "/api/v1/elements/"+c.appID, nil, http.StatusNotFound)
}

// TestConfidentialApplicationVulnerabilities: per chi non vede un'applicazione riservata i suoi rilievi, le sue
// CVE, le eccezioni, le dichiarazioni, le correzioni e le campagne non esistono; chi la vede legge e scrive come prima.
func TestConfidentialApplicationVulnerabilities(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	c := confVulnsSeed(t, e)
	c.hide(t)
	t.Run("letture", func(t *testing.T) { e.retarget(t); c.reads(t) })
	t.Run("scritture negate", func(t *testing.T) { e.retarget(t); c.deniedWrites(t) })
	t.Run("membro", func(t *testing.T) { e.retarget(t); c.memberKeeps(t) })
}

// reads: nessun segno dell'applicazione per chi non la vede; la CVE condivisa resta, senza le sue installazioni.
func (c *confVulns) reads(t *testing.T) {
	a := c.e.a
	routes := []string{"/api/v1/devsecops/vuln/cves", "/api/v1/devsecops/vuln/dashboard", "/api/v1/devsecops/vuln/items", "/api/v1/devsecops/vuln/remedies",
		"/api/v1/devsecops/vuln/exceptions", "/api/v1/devsecops/vuln/statements", "/api/v1/devsecops/vuln/fixes", "/api/v1/devsecops/vuln/campaigns",
		"/api/v1/devsecops/vuln/by-env", "/api/v1/devsecops/vuln/exposure", "/api/v1/devsecops/vuln/override-debts", "/api/v1/devsecops/vuln/prepare",
		"/api/v1/devsecops/interventions", "/api/v1/devsecops/vuln/cves/" + c.sharedCVE, "/api/v1/devsecops/elements/" + c.assetKey + "/panel",
		"/api/v1/devsecops/vuln/items/" + c.webFindID, "/api/v1/devsecops/fix-locks?service=mag-zeta-api",
		"/api/v1/charts/data?source=vulnerabilities&measure=count&by=application", "/api/v1/charts/data?source=vulnerabilities&measure=age&by=month",
		"/api/v1/charts/data?source=vulnerabilities&measure=count&by=severity&filter=" + c.webAppID() + "&pick=critical"}
	for _, who := range []*user{a.dso, a.viewer} {
		for _, r := range routes {
			res := who.doRaw("GET", r, nil)
			for _, m := range append([]string{c.appID, c.svcID, c.findID, c.onlyFindID, c.fixID, c.excID, c.vexID, c.campID}, confVulnsMarkers...) {
				if strings.Contains(res.body, m) {
					t.Errorf("%s: %s legge «%s» di un'applicazione riservata", who.member, r, m)
				}
			}
		}
	}
	c.charts(t)
	for r, want := range map[string]string{"/vuln/cves": c.sharedCVE, "/vuln/cves/" + c.sharedCVE: c.webSvc} {
		if res := a.dso.doRaw("GET", "/api/v1/devsecops"+r, nil); res.status != http.StatusOK || !strings.Contains(res.body, want) {
			t.Errorf("%s: la CVE condivisa deve restare con «%s», stato %d", r, want, res.status)
		}
	}
	for _, r := range []string{"/vuln/cves/" + c.onlyCVE, "/vuln/items/" + c.findID, "/vuln/items/" + c.onlyFindID, "/vuln/fixes/" + c.fixID,
		"/vuln/campaigns/" + c.campID, "/services/" + c.svcID, "/renovate/services/" + c.svcID} {
		a.dso.doRaw("GET", "/api/v1/devsecops"+r, nil).expect(t, http.StatusNotFound)
	}
	if res := a.dso.doRaw("GET", "/api/v1/devsecops/vuln/cves", nil); strings.Contains(res.body, c.onlyCVE) {
		t.Errorf("elenco delle CVE: compare %s, presente solo nell'applicazione riservata", c.onlyCVE)
	}
}

func (c *confVulns) webAppID() string {
	return c.one("select application_element_id::text from findings where tenant_id = $1 and id::text = '" + c.webFindID + "'")
}

// charts: un grafico sulle vulnerabilità conta quelle che chi guarda può aprire, con ogni raggruppamento.
func (c *confVulns) charts(t *testing.T) {
	a := c.e.a
	for _, by := range []string{"application", "severity", "team", "month"} {
		url := "/api/v1/charts/data?source=vulnerabilities&measure=count&by=" + by
		hidden, full := a.dso.do("GET", url, nil, http.StatusOK), a.rm.do("GET", url, nil, http.StatusOK)
		sum := func(d map[string]any) (n float64) {
			for _, g := range d["groups"].([]any) {
				n += g.(map[string]any)["value"].(float64)
			}
			return n
		}
		// Il totale è quello dell'elenco delle vulnerabilità, per chi vede l'applicazione e per chi non la vede.
		for who, d := range map[*user]map[string]any{a.dso: hidden, a.rm: full} {
			want := who.do("GET", "/api/v1/devsecops/vuln/items", nil, http.StatusOK)["distinct"].(float64)
			if d["total"].(float64) != want || sum(d) != want || len(d["items"].([]any)) != int(want) {
				t.Errorf("per %s: totale %v, somma %v e %d voci, attese %v", by, d["total"], sum(d), len(d["items"].([]any)), want)
			}
		}
		if hidden["total"].(float64) != 1 || full["total"].(float64) <= 1 {
			t.Errorf("per %s: %v senza l'applicazione, %v con", by, hidden["total"], full["total"])
		}
	}
}

type confWrite struct {
	name, method, path string
	body               any
}

// deniedWrites: ogni scrittura che ha per bersaglio qualcosa dell'applicazione risponde come per un dato che non
// esiste e lascia le tabelle com'erano.
func (c *confVulns) deniedWrites(t *testing.T) {
	d := "/api/v1/devsecops/vuln/"
	cases := []confWrite{
		{"presa in carico", "POST", d + "bulk", map[string]any{"ids": []string{c.findID}, "action": "take"}},
		{"presa in carico mista", "POST", d + "bulk", map[string]any{"ids": []string{c.findID, c.webFindID}, "action": "take"}},
		{"assegnazione", "POST", d + "bulk", map[string]any{"ids": []string{c.onlyFindID}, "action": "assign", "assignee": c.e.a.rm.member}},
		{"passaggio di consegne", "PUT", d + "items/" + c.findID + "/handoff", map[string]any{"owner": c.e.a.rm.member, "backup": c.e.a.ed.member, "next": "Aggiornare zetalib", "revision": 0}},
		{"eccezione", "POST", d + "exceptions", map[string]any{"ids": []string{c.onlyFindID}, "reason": "Accettato", "until": "2027-02-01"}},
		{"rischio dell'eccezione", "PATCH", d + "exceptions/" + c.excID, map[string]any{"risk": ""}},
		{"revoca dell'eccezione", "POST", d + "exceptions/" + c.excID + "/revoke", map[string]any{"comment": "Ritirata"}},
		{"dichiarazione", "POST", d + "statements", map[string]any{"cve": c.sharedCVE, "application": c.appID, "status": "affected", "note": "Verificato", "until": "2027-02-01"}},
		{"revoca della dichiarazione", "POST", d + "statements/" + c.vexID + "/revoke", map[string]any{"note": "Superata"}},
		{"rilievo a mano", "POST", d + "manual", map[string]any{"application": "MAG", "kind": "audit", "title": "Altro rilievo", "severity": "low"}},
		{"correzione del rilievo a mano", "PATCH", d + "manual/" + c.manualID, map[string]any{"title": "Titolo cambiato"}},
		{"firma della correzione", "POST", d + "fixes/" + c.fixID + "/decision", map[string]any{"decision": "approved"}},
		{"ritiro della correzione", "POST", d + "fixes/" + c.fixID + "/withdraw", map[string]any{"note": "Rotta"}},
		{"nuova campagna", "POST", d + "campaigns", map[string]any{"title": "Altra campagna", "cve": c.onlyCVE}},
		{"chiusura della campagna", "POST", d + "campaigns/" + c.campID + "/close", map[string]any{"note": "Fatta"}},
	}
	for _, w := range cases {
		before := c.e.tableDump(c.e.a, confVulnsTables...)
		res := c.e.a.dso.doRaw(w.method, w.path, w.body)
		if res.status < 400 || res.status >= 500 {
			t.Errorf("%s: stato %d, atteso un rifiuto: %s", w.name, res.status, res.body)
		}
		if after := c.e.tableDump(c.e.a, confVulnsTables...); after != before {
			t.Errorf("%s: la richiesta negata ha modificato i dati", w.name)
		}
	}
}

// memberKeeps: chi fa parte della riservatezza vede ciò che vedeva l'amministratore e ci scrive.
func (c *confVulns) memberKeeps(t *testing.T) {
	rm := c.e.a.rm
	d := "/api/v1/devsecops/vuln/"
	for _, r := range []string{"cves", "cves/" + c.onlyCVE, "items", "items/" + c.findID, "remedies", "exceptions", "statements", "fixes/" + c.fixID, "campaigns/" + c.campID} {
		res := rm.doRaw("GET", d+r, nil)
		if res.status == http.StatusNotFound || (r != "exceptions" && r != "statements" && !strings.Contains(res.body, "zeta") && !strings.Contains(res.body, "Magazzino")) {
			t.Errorf("membro: %s risponde %d senza i dati dell'applicazione: %s", r, res.status, res.body)
		}
	}
	c.e.a.dso.doRaw("GET", d+"items/"+c.webFindID, nil).expect(t, http.StatusOK)
	// Chi agisce sulle vulnerabilità e sta fra i membri della riservatezza scrive come prima.
	dso2 := c.e.a.dso2
	dso2.doRaw("POST", d+"bulk", map[string]any{"ids": []string{c.findID}, "action": "take"}).expect(t, http.StatusOK)
	dso2.doRaw("PATCH", d+"manual/"+c.manualID, map[string]any{"title": "Titolo cambiato"}).expect(t, http.StatusOK)
}
