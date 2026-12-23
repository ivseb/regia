//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

func homeKeys(h map[string]any) string {
	out := []string{}
	for _, v := range h["views"].([]any) {
		out = append(out, v.(map[string]any)["key"].(string))
	}
	return strings.Join(out, ",")
}

// Le viste della pagina iniziale vengono dai ruoli, si tolgono e si aggiungono, ma non danno accessi: una vista di cui
// mancano i permessi non si può aggiungere.
func TestHomeViewsFromRoles(t *testing.T) {
	e := newSGEnv(t, "inizio")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	req := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Etichette elettroniche"}, http.StatusCreated)
	anna, luca := e.member("anna", tenant.MemberInput{Roles: []string{"viewer"}}), e.member("luca", tenant.MemberInput{Roles: []string{"viewer"}})
	for _, role := range []string{"demand_manager", "project_manager"} {
		if _, err := testDB.Owner.Exec(context.Background(), `insert into role_assignments (tenant_id, element_id, role_id, member_id)
			select tenant_id, $1, id, $2 from roles where key = $3 and tenant_id = (select tenant_id from elements where id = $1)`, req["id"], anna.member, role); err != nil {
			t.Fatal(err)
		}
	}
	h := anna.do("GET", "/api/v1/home", nil, http.StatusOK)
	if homeKeys(h) != "requests,projects" || h["overview"] != nil {
		t.Fatalf("home from roles: %v", h)
	}
	if h = luca.do("GET", "/api/v1/home", nil, http.StatusOK); homeKeys(h) != "" {
		t.Fatalf("home without roles: %v", h)
	}
	view := func(k string, tiles any) map[string]any { return map[string]any{"key": k, "tiles": tiles} }
	tiles := []any{map[string]any{"id": "requests_phase", "size": "full"}}
	anna.do("PUT", "/api/v1/home", map[string]any{"overview": nil, "views": []any{view("projects", tiles)}}, http.StatusOK)
	h = anna.do("GET", "/api/v1/home", nil, http.StatusOK)
	if homeKeys(h) != "projects" || len(h["views"].([]any)[0].(map[string]any)["tiles"].([]any)) != 1 || !strings.Contains(strings.Join(homeAvailable(h), ","), "requests") {
		t.Fatalf("home after removing a view: %v", h)
	}
	// Chi non legge le vulnerabilità non può aggiungere «Sicurezza», né un riquadro inventato.
	luca.do("PUT", "/api/v1/home", map[string]any{"views": []any{view("security", nil)}}, http.StatusUnprocessableEntity)
	luca.do("PUT", "/api/v1/home", map[string]any{"views": []any{view("requests", []any{map[string]any{"id": "<b>", "size": "half"}})}}, http.StatusUnprocessableEntity)
	if h = luca.do("PUT", "/api/v1/home", map[string]any{"views": []any{view("requests", nil)}}, http.StatusOK); homeKeys(h) != "requests" {
		t.Fatalf("added view: %v", h)
	}
	if h = anna.do("GET", "/api/v1/home", nil, http.StatusOK); homeKeys(h) != "projects" {
		t.Fatalf("someone else's choice changed this home: %v", h)
	}
}

func homeAvailable(h map[string]any) []string {
	out := []string{}
	for _, x := range h["available"].([]any) {
		out = append(out, x.(string))
	}
	return out
}

// Un grafico conta solo ciò che chi guarda può aprire, anche quando lo ha fatto e condiviso un'altra persona.
func TestChartsCountOnlyWhatIsVisible(t *testing.T) {
	e := newSGEnv(t, "grafici")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	open := func(title string) string {
		return admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)["id"].(string)
	}
	open("Turni dei negozi")
	secret := open("Cessione del ramo")
	admin.do("PUT", "/api/v1/elements/"+secret+"/confidential", map[string]any{"on": true}, http.StatusOK)
	luca := e.member("luca", tenant.MemberInput{Roles: []string{"viewer"}})

	saved := admin.do("POST", "/api/v1/views", map[string]any{"page": "charts", "name": "Richieste per fase", "kind": "report", "scope": "tenant",
		"settings": map[string]any{"source": "requests", "measure": "count", "by": "phase", "form": "bars"}}, http.StatusCreated)
	if s := luca.do("GET", "/api/v1/views/"+saved["id"].(string), nil, http.StatusOK)["settings"].(map[string]any); s["by"] != "phase" {
		t.Fatalf("shared chart: %v", s)
	}
	for _, by := range []string{"phase", "team", "unit", "month"} {
		url := "/api/v1/charts/data?source=requests&measure=count&by=" + by
		mine, all := luca.doRaw("GET", url, nil), admin.do("GET", url, nil, http.StatusOK)
		if strings.Contains(mine.body, "Cessione") || strings.Contains(mine.body, secret) {
			t.Errorf("by %s: a confidential request shows up: %s", by, mine.body)
		}
		seen := luca.do("GET", url, nil, http.StatusOK)
		if all["total"].(float64) != seen["total"].(float64)+1 || len(seen["items"].([]any)) != int(seen["total"].(float64)) {
			t.Errorf("by %s: total %v for luca, %v for admin", by, seen["total"], all["total"])
		}
		if n := len(luca.do("GET", url+"&pick=nothing-here", nil, http.StatusOK)["items"].([]any)); n != 0 {
			t.Errorf("by %s: %d items for a group that does not exist", by, n)
		}
	}
	for _, bad := range []string{"source=projects&measure=count&by=phase", "source=requests&measure=count&by=severity", "source=requests&measure=count&by=phase&filter=x"} {
		luca.do("GET", "/api/v1/charts/data?"+bad, nil, http.StatusUnprocessableEntity)
	}
}

// Il numero di un grafico e il suo elenco usano la stessa regola: una vulnerabilità su due servizi della stessa
// applicazione vale due volte e compare due volte, con il nome del servizio.
func TestChartListsAVulnerabilityOncePerService(t *testing.T) {
	a := dsoReleaseRegressionNew(t).a
	const cve = "CVE-2026-94180"
	for _, name := range []string{"negozio-api", "negozio-batch"} {
		service := map[string]any{"name": name, "repository": "shop/" + name, "application": a.appCode}
		body := map[string]any{"format": "regia.devsecops/v1", "service": service, "version": "1.0.0", "scanner": "grype", "scanned_at": "2026-11-30T08:10:00Z",
			"vulnerabilities": []any{
				map[string]any{"id": cve, "severity": "low", "package": "zetalib", "version": "4.17.20"},
				map[string]any{"id": cve, "severity": "low", "package": "zetalib-extra", "version": "4.17.20"}}}
		if r := a.writeCli.doRaw("POST", "/api/v1/devsecops/vuln-reports", body); r.status >= 300 {
			t.Fatalf("invio di %s: %d %s", name, r.status, r.body)
		}
	}
	d := a.rm.do("GET", "/api/v1/charts/data?source=vulnerabilities&measure=count&by=severity&pick=low", nil, http.StatusOK)
	places := map[string]bool{}
	for _, it := range d["items"].([]any) {
		if m := it.(map[string]any); m["ref"] == cve {
			places[m["note"].(string)] = true
		}
	}
	if n := len(d["items"].([]any)); n != int(d["item_count"].(float64)) || len(places) != 2 {
		t.Errorf("il gruppo ne conta %v e ne elenca %d, in %v", d["item_count"], n, places)
	}
}
