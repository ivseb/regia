//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Il change nato dal rilascio di un'applicazione riservata resta un elemento visibile, ma la sua scheda non deve
// dire a chi non vede l'applicazione quale servizio e quale versione sono usciti: sono dati dell'applicazione.
func TestConfidentialApplicationChangeCard(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	a := e.a
	var mag string
	for _, it := range a.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["code"] == "MAG" {
			mag = m["id"].(string)
		}
	}
	svc := map[string]any{"name": "mag-change-api", "repository": "shop/mag-change-api", "application": "MAG"}
	at := "2026-11-20T08:00:00Z"
	for path, body := range map[string]map[string]any{
		"/api/v1/devsecops/releases":    {"service": svc, "version": "8.31.5", "environment": "prod", "change_number": "CHG-8315", "at": at},
		"/api/v1/devsecops/deployments": {"service": svc, "version": "8.31.5", "environment": "prod", "status": "succeeded", "at": at, "external_ref": "d8315", "change_number": "CHG-8315"},
	} {
		body["format"] = "regia.devsecops/v1"
		a.writeCli.doRaw("POST", path, body).expect(t, http.StatusAccepted)
	}
	var change string
	if err := e.d.Owner.QueryRow(context.Background(), "select element_id::text from changes where tenant_id = $1 and number = 'CHG-8315'", a.tenantID).Scan(&change); err != nil {
		t.Fatal(err)
	}
	card := func(who *user) string { return who.doRaw("GET", "/api/v1/changes/"+change, nil).body }
	if c := card(a.dso); !strings.Contains(c, "mag-change-api") || !strings.Contains(c, "8.31.5") {
		t.Fatalf("prima della riservatezza la scheda del change non mostra il rilascio: %s", c)
	}
	a.admin.do("PUT", "/api/v1/elements/"+mag+"/confidential", map[string]any{"on": true, "members": []string{a.rm.member}}, http.StatusOK)

	for name, who := range map[string]*user{"responsabile DevSecOps fuori dalla riservatezza": a.dso, "lettore": a.viewer} {
		c := who.doRaw("GET", "/api/v1/changes/"+change, nil)
		c.expect(t, http.StatusOK)
		for _, sign := range []string{"mag-change-api", "8.31.5", "Magazzino"} {
			if strings.Contains(c.body, sign) {
				t.Errorf("%s: la scheda del change mostra %q dell'applicazione riservata", name, sign)
			}
		}
	}
	if c := card(a.rm); !strings.Contains(c, "mag-change-api") || !strings.Contains(c, "8.31.5") {
		t.Fatalf("chi vede l'applicazione non trova più il rilascio nella scheda del change: %s", c)
	}
}

// La storia del change dice da quale rilascio è nato, con il nome del servizio e la versione: chi non vede
// l'applicazione riservata non trova quella voce, chi la vede sì.
func TestConfidentialApplicationChangeHistory(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	a := e.a
	var mag string
	for _, it := range a.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["code"] == "MAG" {
			mag = m["id"].(string)
		}
	}
	svc := map[string]any{"name": "mag-history-api", "repository": "shop/mag-history-api", "application": "MAG"}
	a.writeCli.doRaw("POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1", "service": svc, "version": "8.44.2",
		"environment": "prod", "change_number": "CHG-8442", "at": "2026-11-21T08:00:00Z"}).expect(t, http.StatusAccepted)
	var change string
	if err := e.d.Owner.QueryRow(context.Background(), "select element_id::text from changes where tenant_id = $1 and number = 'CHG-8442'", a.tenantID).Scan(&change); err != nil {
		t.Fatal(err)
	}
	history := func(who *user) string {
		r := who.doRaw("GET", "/api/v1/elements/"+change+"/activity", nil)
		r.expect(t, http.StatusOK)
		return r.body
	}
	if h := history(a.dso); !strings.Contains(h, "mag-history-api") || !strings.Contains(h, "8.44.2") {
		t.Fatalf("prima della riservatezza la storia del change non dice da quale rilascio è nato: %s", h)
	}
	a.admin.do("PUT", "/api/v1/elements/"+mag+"/confidential", map[string]any{"on": true, "members": []string{a.rm.member}}, http.StatusOK)

	for name, who := range map[string]*user{"responsabile DevSecOps fuori dalla riservatezza": a.dso, "lettore": a.viewer} {
		h := history(who)
		for _, sign := range []string{"mag-history-api", "8.44.2"} {
			if strings.Contains(h, sign) {
				t.Errorf("%s: la storia del change mostra %q dell'applicazione riservata", name, sign)
			}
		}
	}
	if h := history(a.rm); !strings.Contains(h, "mag-history-api") || !strings.Contains(h, "8.44.2") {
		t.Fatalf("chi vede l'applicazione non trova più il rilascio nella storia del change: %s", h)
	}
}
