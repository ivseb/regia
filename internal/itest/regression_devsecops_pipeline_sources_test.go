//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// L'origine dei dati di un'applicazione (repository e ramo letti da GitHub) si cambia dalla scheda
// dell'applicazione: serve il connettore GitHub, quindi qui si usa il finto GitHub delle altre prove.

func dsoPipelineSourcesSetup(t *testing.T) (e *ghEnv, url string, body map[string]any) {
	t.Helper()
	e = newGHEnv(t)
	integration, _ := e.setup()
	e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": true, "discovery": true, "devsecops": true}}, http.StatusOK)
	repo := e.repos(integration)["esempio/ordini-api"]
	app := repo["application"].(map[string]any)["id"].(string)
	url = "/api/v1/devsecops/elements/" + app + "/sources"
	body = map[string]any{"repository": repo["id"], "branch": "release/next", "enabled": true, "reason": "Verifica del ramo della simulazione"}
	return e, url, body
}

func dsoPipelineSourcesCount(t *testing.T, e *ghEnv) int {
	t.Helper()
	var n int
	if err := needDB(t).Owner.QueryRow(context.Background(), "select count(*) from application_sources where tenant_id = $1", e.ten.TenantID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRegressionDevSecOpsPipelineSourcesAllowed(t *testing.T) {
	e, url, body := dsoPipelineSourcesSetup(t)
	before := dsoPipelineSourcesCount(t, e)
	e.admin.do("PUT", url, body, http.StatusOK)
	if after := dsoPipelineSourcesCount(t, e); after != before+1 {
		t.Fatalf("l'origine dei dati non è stata salvata: %d righe prima, %d dopo", before, after)
	}
	item := e.admin.do("GET", url, nil, http.StatusOK)["items"].([]any)[0].(map[string]any)
	if item["branch"] != "release/next" || item["enabled"] != true {
		t.Fatalf("origine riletta: %v", item)
	}
}

func TestRegressionDevSecOpsPipelineSourcesDenied(t *testing.T) {
	e, url, body := dsoPipelineSourcesSetup(t)
	before := dsoPipelineSourcesCount(t, e)
	// Chi non vede l'applicazione per lui non esiste: 404, come fissa la prova delle regole dell'origine.
	createPlainMember(t, e).doRaw("PUT", url, body).expect(t, http.StatusNotFound)
	anonClient(t, e.base).doRaw("PUT", url, body).expect(t, http.StatusUnauthorized)
	if after := dsoPipelineSourcesCount(t, e); after != before {
		t.Fatalf("una richiesta senza permesso ha scritto: %d righe prima, %d dopo", before, after)
	}
}

func TestRegressionDevSecOpsPipelineSourcesIsolated(t *testing.T) {
	e, url, body := dsoPipelineSourcesSetup(t)
	other := newGHEnv(t)
	before := dsoPipelineSourcesCount(t, e)
	// L'amministratore dell'altra organizzazione nomina l'applicazione della prima.
	other.admin.doRaw("PUT", url, body).expect(t, http.StatusNotFound)
	if after := dsoPipelineSourcesCount(t, e); after != before {
		t.Fatalf("l'altra organizzazione ha scritto nella prima: %d righe prima, %d dopo", before, after)
	}
	if n := dsoPipelineSourcesCount(t, other); n != 0 {
		t.Fatalf("la richiesta respinta ha scritto nell'organizzazione di chi la fa: %d", n)
	}
}
