package checkmarx

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"regia/internal/modules/devsecops/contract"
)

// ErrFormat: il file non è quello dei risultati di Checkmarx One.
var ErrFormat = errors.New("il file non è il JSON dei risultati di Checkmarx One (manca «results»)")

// result è un risultato del file JSON. I pezzi di codice (snippet) non si leggono: per un segreto sono il segreto.
type result struct {
	Type         string `json:"type"`
	ID           string `json:"id"`
	SimilarityID string `json:"similarityId"`
	Status       string `json:"status"`
	State        string `json:"state"`
	Severity     string `json:"severity"`
	Description  string `json:"description"`
	Data         struct {
		QueryName          string `json:"queryName"`
		Group              string `json:"group"`
		Platform           string `json:"platform"`
		Expected           string `json:"expectedValue"`
		Value              string `json:"value"`
		Filename           string `json:"filename"`
		Line               int    `json:"line"`
		PackageIdentifier  string `json:"packageIdentifier"`
		RecommendedVersion any    `json:"recommendedVersion"`
		PackageName        string `json:"packageName"`
		PackageVersion     string `json:"packageVersion"`
		ImageName          string `json:"imageName"`
		ImageTag           string `json:"imageTag"`
		ImageFile          string `json:"imageFilePath"`
		RuleName           string `json:"ruleName"`
		RuleDescription    string `json:"ruleDescription"`
		Validity           string `json:"validity"`
		Nodes              []struct {
			File string `json:"fileName"`
			Line int    `json:"line"`
		} `json:"nodes"`
	} `json:"data"`
	Vulnerability struct {
		CVE string `json:"cveName"`
	} `json:"vulnerabilityDetails"`
}

// kindOf riconosce il tipo di un risultato; vuoto per quelli che Regia non tiene (per esempio il voto del repository).
func kindOf(t string) string {
	switch t = strings.ToLower(t); {
	case t == "sca":
		return Libraries
	case t == "containers" || t == "container":
		return Containers
	case t == "kics" || t == "iac":
		return Config
	case strings.Contains(t, "secret"):
		return Secrets
	case t == "sast":
		return Code
	}
	return ""
}

// Parse legge il file dei risultati di una scansione. kinds sono i tipi analizzati: il file non li dice, e senza saperli
// un tipo privo di risultati non si distingue da uno non analizzato. ignored conta i risultati di tipi che Regia non tiene.
func Parse(b []byte, kinds []string, at time.Time) (d *Delivery, ignored int, err error) {
	var file struct {
		Results []json.RawMessage `json:"results"`
	}
	if json.Unmarshal(b, &file) != nil || file.Results == nil {
		return nil, 0, ErrFormat
	}
	d = newDelivery("", "")
	d.ScannedAt = at
	for _, k := range kinds {
		d.Covers(k)
	}
	for i, raw := range file.Results {
		var r result
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, 0, fmt.Errorf("il risultato %d non si legge: %w", i+1, err)
		}
		kind := kindOf(r.Type)
		if kind == "" {
			ignored++
			continue
		}
		d.Covers(kind)
		if !fixed(r.Status) {
			r.addTo(d, kind)
		}
	}
	return d, ignored, nil
}

func (r result) addTo(d *Delivery, kind string) {
	x := r.Data
	switch kind {
	case Libraries:
		v := library(first(x.PackageIdentifier, x.PackageName))
		v.ID, v.Severity, v.Summary, v.ToolState = first(r.Vulnerability.CVE, r.ID), r.Severity, clean(r.Description), state(r.State)
		if s, ok := x.RecommendedVersion.(string); ok {
			v.FixedIn = s
		}
		d.addVulnerability(kind, v)
	case Containers:
		d.addVulnerability(kind, contract.Vulnerability{ID: first(r.Vulnerability.CVE, r.ID), Package: x.PackageName, Version: x.PackageVersion, Severity: r.Severity,
			Summary: clean(r.Description), Layer: "image", Image: imageName(x.ImageName, x.ImageTag), ImageFile: x.ImageFile, ToolState: state(r.State)})
	case Config:
		d.addFinding(kind, contract.CodeFinding{Rule: x.QueryName, Severity: r.Severity, File: x.Filename, Line: x.Line, Summary: clean(r.Description),
			Expected: x.Expected, Actual: x.Value, Platform: x.Platform, Group: x.Group, ToolState: state(r.State), Fingerprint: first(r.SimilarityID, r.ID)})
	case Secrets:
		d.addFinding(kind, contract.CodeFinding{Rule: x.RuleName, Severity: r.Severity, File: x.Filename, Line: x.Line, Summary: clean(x.RuleDescription),
			Validity: x.Validity, ToolState: state(r.State), Fingerprint: first(r.SimilarityID, r.ID)})
	default:
		f := contract.CodeFinding{Rule: x.QueryName, Severity: r.Severity, Summary: strings.ReplaceAll(x.QueryName, "_", " "), Group: x.Group,
			ToolState: state(r.State), Fingerprint: first(r.SimilarityID, r.ID)}
		if len(x.Nodes) > 0 { // il primo nodo è dove entra il dato: da lì si comincia a correggere
			f.File, f.Line = x.Nodes[0].File, x.Nodes[0].Line
		}
		d.addFinding(kind, f)
	}
}

func first(options ...string) string {
	for _, s := range options {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}
