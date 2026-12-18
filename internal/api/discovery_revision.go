package api

import (
	"strings"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/connectors/github"
)

// Lo stesso riferimento deve risultare ancora valido prima e dopo l'accesso a GitHub.
func (v *discoveryEvidence) selectRevisions(e *discoveryEnv, tx pgx.Tx, mapping map[string]string, targets github.Targets) error {
	mode := mapping["scope"]
	value := strings.TrimSpace(mapping["value"])
	environment := strings.TrimSpace(mapping["environment"])
	if len(value) > 180 || len(environment) > 120 {
		return engine.ErrForbidden
	}
	if mode != "" && len(v.Repositories) == 0 {
		v.MissingRef = true
	}
	v.Deep = mapping["depth"] == "deep"
	for _, name := range v.Repositories {
		target := targets[name]
		switch mode {
		case "":
		case "branch", "compare":
			if len(v.Repositories) != 1 || mapping["repo"] == "@auto" || !github.ValidSourceBranch(value) || value == "" {
				return engine.ErrForbidden
			}
			if mode == "compare" {
				if target.Reference() == value {
					return engine.ErrConflict
				}
				v.Targets = append(v.Targets, target)
			}
			target.Branch = value
		case "production", "release", "vulnerability", "project":
			if mode == "project" && e.off["projects"] {
				return engine.ErrForbidden
			}
			sha, err := devsecops.AnalysisRevision(e.ctx, tx, target.Repository, mode, value, environment)
			if err != nil {
				return err
			}
			if len(sha) != 40 {
				v.MissingRef = true
				continue
			}
			target.Commit = sha
			target.Branch = ""
		default:
			return engine.ErrForbidden
		}
		v.Targets = append(v.Targets, target)
	}
	return nil
}
