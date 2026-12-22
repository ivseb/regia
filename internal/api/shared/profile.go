package shared

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Il profilo riduce il perimetro di lavoro. L'abilitazione a leggere CVE viene sempre dal ruolo.
func CveFocus(ctx context.Context, tx pgx.Tx, p *auth.Principal) (bool, []string, error) {
	if p.Can(rbac.TenantAdmin) || !p.Can(rbac.VulnRead) || p.MemberID == "" {
		return false, nil, nil
	}
	features, err := devsecops.CVEProfileFeatures(ctx, tx, p.MemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	return err == nil, features, err
}

// La ricezione e la consultazione delle prove CVE sono comuni. Il profilo limita
// le aree operative lasciando in vigore i controlli di autorizzazione di ciascuna.
func featureOf(method, path string) string {
	rest := strings.TrimPrefix(path, "/api/v1/")
	if rest == "devsecops/releases" && method == "POST" {
		return ""
	}
	first := strings.SplitN(rest, "/", 2)[0]
	if strings.HasPrefix(rest, "devsecops/") {
		switch strings.SplitN(strings.TrimPrefix(rest, "devsecops/"), "/", 2)[0] {
		case "artifact-evidence":
			return "releases"
		case "cab":
			return "cab"
		case "env-matrix", "journeys":
			return "inventory"
		case "changes":
			return "changes"
		case "releases", "release-board", "scope", "asset-releases", "release-plans", "release-settings", "gate":
			return "releases"
		case "ops":
			return "operations"
		case "elements":
			if strings.HasSuffix(rest, "/gate") {
				return "releases"
			}
		}
	}
	switch first {
	case "changes", "change-models", "change-blackouts":
		return "changes"
	case "security-tests":
		return "security_tests"
	case "release-gate":
		return "releases"
	}
	if rest == "ai/release-notes" {
		return "releases"
	}
	return ""
}

func optionalProcess(method, path string) bool { return featureOf(method, path) != "" }

func (s *State) processHidden(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if !optionalProcess(r.Method, r.URL.Path) || p.Can(rbac.TenantAdmin) || !p.Can(rbac.VulnRead) {
		return false
	}
	var excluded bool
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		focus, features, err := CveFocus(r.Context(), tx, p)
		excluded = focus && !slices.Contains(features, featureOf(r.Method, r.URL.Path))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return true
	}
	if excluded {
		WriteProblem(w, r, http.StatusNotFound, "module.disabled", "processo escluso dal profilo CVE")
	}
	return excluded
}
