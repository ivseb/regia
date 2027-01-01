//go:build devtools

package itest

import (
	"net/http"
	"testing"
	"time"

	"regia/internal/modules/devsecops/devboard"
)

// La stessa rotta delle pipeline restituisce il riepilogo o la cronologia.
// Gli elenchi popolati verificano anche le chiavi dei documenti annidati.
func TestDevSecOpsDeskDocuments(t *testing.T) {
	p := newPostureEnv(t)
	a := p.e.a
	const base = "/api/v1/devsecops"
	p.built(t, p.webService(), "main", "aaaaaaa1", "failed", 2, 0)
	p.built(t, p.webService(), "main", "bbbbbbb2", "passed", 1, 0)
	p.webRuns(t, "prod", "1.0.0", 21)
	fleet := requireSQLDocument[devboard.PipelineFleetView](t, a.dso.doRaw("GET", base+"/pipelines?q="+urlq(p.webSvc), nil))
	if len(fleet.Items) != 1 || fleet.Items[0].RecoverySeconds == nil || len(fleet.Items[0].Checks) == 0 {
		t.Fatalf("servizio o controlli mancanti: %+v", fleet)
	}
	history := requireSQLDocument[devboard.PipelineHistoryView](t, a.dso.doRaw("GET", base+"/pipelines?service="+fleet.Items[0].ID, nil))
	if history.Total != 2 || len(history.Items) != 2 || history.Items[0].Verdict != "passed" {
		t.Fatalf("cronologia del servizio inattesa: %+v", history)
	}
	delivery := requireSQLDocument[devboard.DeliveryView](t, a.dso.doRaw("GET", base+"/delivery-summary?application="+p.webApp, nil))
	if delivery.Successful != 1 || delivery.RecoverySeconds != nil {
		t.Fatalf("riepilogo delle consegne inatteso: %+v", delivery)
	}

	supplier := a.admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "Fornitore web"}, http.StatusCreated)
	a.admin.do("POST", "/api/v1/suppliers/"+supplier["id"].(string)+"/assignments", map[string]any{
		"application": a.appKey, "ends_on": time.Now().AddDate(0, 0, 90).Format(time.DateOnly),
	}, http.StatusCreated)
	exposure := requireSQLDocument[devboard.ExposureView](t, a.admin.doRaw("GET", base+"/vuln/exposure", nil))
	if len(exposure.Items) == 0 || len(exposure.Suppliers) != 1 || exposure.Suppliers[0].Issues == 0 {
		t.Fatalf("esposizione senza rilievi o fornitore: %+v", exposure)
	}
}
