//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Chi modifica il rilascio di un asset decide solo sulle applicazioni che vede. Se una delle applicazioni
// lasciate fuori dal rilascio diventa riservata, il salvataggio di chi non la vede non deve cancellare
// quell'esclusione: per chi la vede tornerebbe fra le applicazioni «da decidere».
func TestAssetReleaseKeepsExclusionOfHiddenApplication(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	a := e.a
	var mag string
	for _, it := range a.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["code"] == "MAG" {
			mag = m["id"].(string)
		}
	}
	items := []any{map[string]any{"application": a.appCode, "version": "7.10.0"}}
	rel := a.rm.do("POST", "/api/v1/devsecops/asset-releases", map[string]any{"asset": a.assetKey, "change": "CHG-7100", "planned_for": "2026-12-11", "items": items}, http.StatusCreated)["id"].(string)
	excluded := func() bool {
		var in bool
		if err := e.d.Owner.QueryRow(context.Background(), "select $2::uuid = any(excluded) from asset_releases where tenant_id = $1 and id = $3", a.tenantID, mag, rel).Scan(&in); err != nil {
			t.Fatal(err)
		}
		return in
	}
	if !excluded() {
		t.Fatal("alla creazione l'applicazione non scelta non risulta fra le escluse")
	}
	a.admin.do("PUT", "/api/v1/elements/"+mag+"/confidential", map[string]any{"on": true, "members": []string{a.rm.member}}, http.StatusOK)

	a.dso.do("PUT", "/api/v1/devsecops/asset-releases/"+rel, map[string]any{"planned_for": "2026-12-12", "items": items}, http.StatusOK)
	if !excluded() {
		t.Fatal("il salvataggio di chi non vede l'applicazione riservata ne ha cancellato l'esclusione")
	}
	// Chi la vede continua a decidere: salvando senza metterla nel rilascio resta esclusa, una volta sola.
	a.rm.do("PUT", "/api/v1/devsecops/asset-releases/"+rel, map[string]any{"planned_for": "2026-12-12", "items": items}, http.StatusOK)
	var n int
	if err := e.d.Owner.QueryRow(context.Background(), "select count(*) from asset_releases, unnest(excluded) x where tenant_id = $1 and id = $3 and x = $2::uuid", a.tenantID, mag, rel).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("l'esclusione dell'applicazione compare %d volte, attesa 1", n)
	}
}
