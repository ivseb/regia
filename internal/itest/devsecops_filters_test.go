//go:build devtools

package itest

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"
)

// Ciò che si sceglie o si cerca in DevSecOps guarda tutti i dati: le applicazioni che hanno chiuso tutto restano
// nel menu e si trovano per chiave, e il totale dei rilasci è quello dei filtri, non quello della pagina.
func TestDevsecopsFiltersLookAtEverything(t *testing.T) {
	e := newAvantiEnv(t, "dsfilt")
	n := func(m map[string]any, k string) int { f, _ := m[k].(float64); return int(f) }
	service := map[string]any{"name": "polizze-core", "application": "POL"}
	for _, v := range []string{"1.0.0", "1.1.0", "2.0.0"} {
		e.release("prod", v, "")
	}
	e.push("vuln-reports", map[string]any{"service": service, "version": "2.0.0", "scanner": "grype", "scanned_at": time.Now().UTC().Format(time.RFC3339),
		"vulnerabilities": []any{map[string]any{"id": "CVE-2026-71001", "severity": "high", "package": "libuno", "version": "1.0", "fixed_in": "1.1"}}})
	if _, err := e.d.Owner.Exec(context.Background(), `update findings set stage = 'closed', closed_reason = 'manual', closed_at = now() where tenant_id = $1`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}

	filter := chgObj(e.admin.do("GET", "/api/v1/devsecops/vuln/dashboard?origin=all", nil, http.StatusOK)["filters"])
	apps := chgList(filter["applications"])
	if len(apps) != 1 {
		t.Fatalf("applicazioni del menu con sole vulnerabilità chiuse: %s", jsonString(filter))
	}
	key := str(chgObj(apps[0])["key"])
	if key == "" {
		t.Fatalf("applicazione senza chiave: %s", jsonString(apps))
	}
	if l := e.admin.do("GET", "/api/v1/devsecops/vuln/items?origin=all&stage=closed&q="+key, nil, http.StatusOK); n(l, "total") != 1 {
		t.Errorf("ricerca per chiave %s: %v righe, attesa 1", key, l["total"])
	}

	for query, want := range map[string][2]int{"limit=2": {2, 3}, "limit=2&offset=2": {1, 3}, "limit=2&offset=10": {0, 3}, "limit=2&q=2.0.0": {1, 1}, "q=assente": {0, 0}} {
		l := e.rm.do("GET", "/api/v1/devsecops/releases?"+query, nil, http.StatusOK)
		if len(chgList(l["items"])) != want[0] || n(l, "total") != want[1] {
			t.Errorf("rilasci con %q: %d righe su %v, attese %d su %d", query, len(chgList(l["items"])), l["total"], want[0], want[1])
		}
	}
}

// Anche correzioni e operazioni si cercano con la chiave dell'applicazione, che è ciò che portano i link.
func TestFixesAndOperationsSearchByApplicationKey(t *testing.T) {
	e := newAvantiEnv(t, "fxcerca")
	e.release("prod", "1.0.0", "")
	var key string
	if err := e.d.Owner.QueryRow(context.Background(), `select ae.ref from services s join elements ae on ae.tenant_id = s.tenant_id and ae.id = s.application_element_id
		where s.tenant_id = $1 and s.name = 'polizze-core'`, e.ten.TenantID).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.Owner.Exec(context.Background(), `with s as (select tenant_id, id, application_element_id from services where tenant_id = $1 and name = 'polizze-core'),
		f as (insert into fix_attempts (tenant_id, id, number, service_id, application_element_id, ref, status, first_at, updated_at)
			select tenant_id, gen_random_uuid(), 1, id, application_element_id, 'fix/libuno', 'proposed', now(), now() from s)
		insert into ops_requests (tenant_id, number, kind, service_id, application_element_id, params_key, status, created_at, updated_at)
			select tenant_id, 1, 'rescan', id, application_element_id, 'service=' || id || ';', 'succeeded', now(), now() from s`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	for _, list := range []string{"vuln/fixes?status=all&", "ops/requests?"} {
		for text, want := range map[string]float64{key: 1, "assente": 0} {
			if l := e.admin.do("GET", "/api/v1/devsecops/"+list+"q="+text, nil, http.StatusOK); l["total"] != want {
				t.Errorf("%sq=%s: %v righe, attese %v", list, text, l["total"], want)
			}
		}
	}
}

// La produzione si cerca con il nome che si legge a schermo, comunque la chiami la pipeline.
func TestGateDecisionsSearchByShownEnvironment(t *testing.T) {
	e := newAvantiEnv(t, "gtcerca")
	e.release("prod", "1.0.0", "")
	bearerDo(t, e.srv.URL, e.ciTok, "POST", "/api/v1/devsecops/gate", map[string]any{"format": "regia.devsecops/v1", "application": "POL",
		"service": "polizze-core", "environment": "prod", "version": "1.0.0", "commit": "abc1234"}, http.StatusOK)
	for query, want := range map[string]int{"produzione": 1, "Production": 1, "prod": 1, "polizze produzione": 1, "collaudo": 0} {
		l := e.rm.do("GET", "/api/v1/devsecops/gate/decisions?offset=0&limit=10&q="+url.QueryEscape(query), nil, http.StatusOK)
		if got := len(chgList(l["items"])); got != want {
			t.Errorf("ricerca %q: %d decisioni, attese %d", query, got, want)
		}
	}
}
