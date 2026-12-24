package pipeline

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"regia/internal/modules/devsecops/contract"
)

// kicsReport è il JSON di KICS: dice, a differenza del suo SARIF, anche che cosa ci si aspettava di trovare.
type kicsReport struct {
	Version string `json:"kics_version"`
	Queries []struct {
		Name        string `json:"query_name"`
		URL         string `json:"query_url"`
		Severity    string `json:"severity"`
		Platform    string `json:"platform"`
		Category    string `json:"category"`
		Description string `json:"description"`
		Files       []struct {
			Name       string `json:"file_name"`
			Similarity string `json:"similarity_id"`
			Line       int    `json:"line"`
			Expected   string `json:"expected_value"`
			Actual     string `json:"actual_value"`
		} `json:"files"`
	} `json:"queries"`
}

func parseKICS(raw []byte) (out []contract.CodeFinding, prints []string, err error) {
	var r kicsReport
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, nil, fmt.Errorf("il report di KICS non si legge: %w", err)
	}
	for _, q := range r.Queries {
		if strings.EqualFold(q.Severity, "trace") {
			continue
		}
		for _, f := range q.Files {
			out = append(out, contract.CodeFinding{Rule: q.Name, Severity: q.Severity, File: repoPath(f.Name), Line: f.Line, Summary: q.Description,
				URL: q.URL, Expected: f.Expected, Actual: f.Actual, Platform: q.Platform, Group: q.Category})
			prints = append(prints, f.Similarity)
			if len(out) > maxCodeFindings {
				return out, prints, nil
			}
		}
	}
	return out, prints, nil
}

// repoPath toglie da un percorso i passi verso l'alto: gli strumenti lo scrivono a partire da dove girano.
func repoPath(p string) string {
	p = path.Clean(strings.ReplaceAll(p, "\\", "/"))
	for strings.HasPrefix(p, "../") {
		p = p[3:]
	}
	return p
}

// parseCodeReport riconosce il formato dal contenuto: il JSON di KICS, oppure SARIF.
func parseCodeReport(category string, raw []byte) (tool string, out []contract.CodeFinding, prints []string, err error) {
	var probe struct {
		KICS    string          `json:"kics_version"`
		Queries json.RawMessage `json:"queries"`
		Runs    json.RawMessage `json:"runs"`
	}
	if json.Unmarshal(raw, &probe) == nil && probe.Runs == nil && (probe.KICS != "" || probe.Queries != nil) {
		out, prints, err = parseKICS(raw)
		return "kics", out, prints, err
	}
	return parseSARIF(category, raw)
}
