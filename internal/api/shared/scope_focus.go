package shared

import (
	"net/http"
	"strings"

	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// La preferenza della scheda non modifica mai autorizzazioni, impostazioni,
// operazioni di scrittura o accesso diretto a una scheda.
func withScope(r *http.Request, p *auth.Principal) *http.Request {
	if r.Method != http.MethodGet || p.MemberID == "" {
		return r
	}
	id := r.Header.Get("X-Regia-Scope")
	if id == "" {
		id = r.URL.Query().Get("scope_id")
	}
	if id == "" || !scopedCollection(strings.TrimPrefix(r.URL.Path, "/api/v1/")) {
		return r
	}
	if !engine.IsUUID(id) {
		id = "00000000-0000-0000-0000-000000000000"
	}
	return r.WithContext(db.WithScope(r.Context(), id, p.Can("tenant.admin")))
}

func scopedCollection(path string) bool {
	switch path {
	case "elements", "projects", "projects/portfolio", "programs", "demand/roadmap", "portfolio/ranking", "portfolio/ranking.csv", "portfolio/control-room",
		"dashboard/portfolio", "portal", "work/spaces", "kb/home", "kb/spaces", "kb/refs",
		"testing/cycles", "testing/plan", "testing/spaces", "discovery", "architecture/applications", "architecture/assets",
		"risks", "risks.csv", "risk/dashboard", "security-tests", "changes", "changes/calendar", "devsecops/services", "devsecops/releases", "devsecops/env-matrix",
		"devsecops/overview", "devsecops/env-matrix/exposure", "devsecops/pipeline-checks", "devsecops/gate/decisions",
		"devsecops/vuln/items", "devsecops/vuln/cves", "devsecops/vuln/fixes", "devsecops/installations",
		"devsecops/dora", "devsecops/dora/drilldown", "devsecops/interventions", "devsecops/vuln/dashboard", "devsecops/vuln/findings",
		"devsecops/vuln/by-env", "devsecops/vuln/exposure", "devsecops/vuln/remedies":
		return true
	}
	return strings.HasPrefix(path, "work/spaces/") && (strings.HasSuffix(path, "/board") || strings.HasSuffix(path, "/backlog"))
}
