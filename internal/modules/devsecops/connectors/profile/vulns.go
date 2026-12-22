package profile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"regia/internal/modules/devsecops/contract"
)

// SBOMFormat riconosce il formato di un SBOM (cyclonedx | spdx).
func SBOMFormat(raw []byte, want string) (string, error) {
	var head struct {
		BOMFormat   string `json:"bomFormat"`
		SPDXVersion string `json:"spdxVersion"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return "", fmt.Errorf("l'SBOM non è un JSON valido")
	}
	got := ""
	switch {
	case strings.EqualFold(head.BOMFormat, "CycloneDX"):
		got = "cyclonedx"
	case head.SPDXVersion != "":
		got = "spdx"
	}
	if got == "" {
		return "", fmt.Errorf("formato dell'SBOM non riconosciuto (attesi CycloneDX o SPDX in JSON)")
	}
	if want != "" && want != "auto" && want != got {
		return "", fmt.Errorf("l'SBOM è %s, il profilo si aspetta %s", got, want)
	}
	return got, nil
}

// SBOMComponents conta i componenti di un SBOM (per l'anteprima).
func SBOMComponents(raw []byte) int {
	var doc struct {
		Components []json.RawMessage `json:"components"`
		Packages   []json.RawMessage `json:"packages"`
	}
	_ = json.Unmarshal(raw, &doc)
	return len(doc.Components) + len(doc.Packages)
}

// ParseVulnReport legge un report delle vulnerabilità (grype, trivy o il JSON del contratto).
func ParseVulnReport(raw []byte, format string) (*contract.VulnReport, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, fmt.Errorf("report vuoto")
	}
	if format == "" || format == "auto" {
		format = detectVulnFormat(raw)
		if format == "" {
			return nil, fmt.Errorf("formato del report non riconosciuto (attesi grype, trivy o il JSON del contratto)")
		}
	}
	var rep *contract.VulnReport
	var err error
	switch format {
	case "grype":
		rep, err = parseGrype(raw)
	case "trivy":
		rep, err = parseTrivy(raw)
	case "contract":
		rep = &contract.VulnReport{}
		err = json.Unmarshal(raw, rep)
		if rep.Scanner == "" {
			rep.Scanner = "other"
		}
	default:
		return nil, fmt.Errorf("formato %q non gestito", format)
	}
	if err != nil {
		return nil, fmt.Errorf("report %s non leggibile: %v", format, err)
	}
	rep.Vulnerabilities = dedupVulns(rep.Vulnerabilities)
	return rep, nil
}

func detectVulnFormat(raw []byte) string {
	if raw[0] == '[' {
		var arr []map[string]json.RawMessage
		if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 {
			if _, ok := arr[0]["vulnerability"]; ok {
				return "grype"
			}
		}
		if len(arr) == 0 {
			return "grype"
		}
		return ""
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return ""
	}
	if _, ok := top["matches"]; ok {
		return "grype"
	}
	if _, ok := top["Results"]; ok {
		return "trivy"
	}
	if _, ok := top["SchemaVersion"]; ok {
		return "trivy"
	}
	if _, ok := top["vulnerabilities"]; ok {
		return "contract"
	}
	return ""
}

type grypeMatch struct {
	Vulnerability struct {
		ID         string   `json:"id"`
		Severity   string   `json:"severity"`
		DataSource string   `json:"dataSource"`
		URLs       []string `json:"urls"`
		Fix        struct {
			Versions []string `json:"versions"`
			State    string   `json:"state"`
		} `json:"fix"`
	} `json:"vulnerability"`
	Related []struct {
		ID string `json:"id"`
	} `json:"relatedVulnerabilities"`
	Artifact struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Type    string `json:"type"`
		PURL    string `json:"purl"`
	} `json:"artifact"`
}

// Tipi di pacchetto dell'immagine (sistema operativo e runtime): una ricostruzione li corregge.
var imageTypes = map[string]bool{"deb": true, "rpm": true, "apk": true, "alpm": true, "portage": true, "nix": true, "binary": true, "linux-kernel": true}

func parseGrype(raw []byte) (*contract.VulnReport, error) {
	var matches []grypeMatch
	rep := &contract.VulnReport{Scanner: "grype"}
	if raw[0] == '[' {
		if err := json.Unmarshal(raw, &matches); err != nil {
			return nil, err
		}
	} else {
		var doc struct {
			Matches    []grypeMatch `json:"matches"`
			Descriptor struct {
				Timestamp string `json:"timestamp"`
			} `json:"descriptor"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, err
		}
		matches = doc.Matches
		if t, err := time.Parse(time.RFC3339Nano, doc.Descriptor.Timestamp); err == nil {
			rep.ScannedAt = t.UTC()
		}
	}
	for _, m := range matches {
		v := contract.Vulnerability{
			ID: m.Vulnerability.ID, Package: m.Artifact.Name, PURL: m.Artifact.PURL, Version: m.Artifact.Version,
			Severity: normSeverity(m.Vulnerability.Severity), URL: m.Vulnerability.DataSource,
		}
		if v.URL == "" && len(m.Vulnerability.URLs) > 0 {
			v.URL = m.Vulnerability.URLs[0]
		}
		if m.Vulnerability.Fix.State != "not-fixed" && m.Vulnerability.Fix.State != "wont-fix" && len(m.Vulnerability.Fix.Versions) > 0 {
			v.FixedIn = m.Vulnerability.Fix.Versions[0]
		}
		for _, r := range m.Related {
			if r.ID != "" && r.ID != v.ID {
				v.Aliases = append(v.Aliases, r.ID)
			}
		}
		// Un GHSA con un CVE equivalente si riporta con il CVE (stesso identificativo per
		// tutti gli scanner); il GHSA resta tra gli alias.
		if !strings.HasPrefix(v.ID, "CVE-") {
			for i, a := range v.Aliases {
				if strings.HasPrefix(a, "CVE-") {
					v.Aliases[i] = v.ID
					v.ID = a
					break
				}
			}
		}
		if imageTypes[m.Artifact.Type] {
			v.Layer = "image"
		} else if m.Artifact.Type != "" {
			v.Layer = "app"
		}
		if v.ID != "" {
			rep.Vulnerabilities = append(rep.Vulnerabilities, v)
		}
	}
	return rep, nil
}

func parseTrivy(raw []byte) (*contract.VulnReport, error) {
	var doc struct {
		CreatedAt string `json:"CreatedAt"`
		Results   []struct {
			Class           string `json:"Class"`
			Vulnerabilities []struct {
				VulnerabilityID  string `json:"VulnerabilityID"`
				PkgName          string `json:"PkgName"`
				InstalledVersion string `json:"InstalledVersion"`
				FixedVersion     string `json:"FixedVersion"`
				Severity         string `json:"Severity"`
				PrimaryURL       string `json:"PrimaryURL"`
				PkgIdentifier    struct {
					PURL string `json:"PURL"`
				} `json:"PkgIdentifier"`
			} `json:"Vulnerabilities"`
		} `json:"Results"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	rep := &contract.VulnReport{Scanner: "trivy"}
	if t, err := time.Parse(time.RFC3339Nano, doc.CreatedAt); err == nil {
		rep.ScannedAt = t.UTC()
	}
	for _, r := range doc.Results {
		layer := "app"
		if r.Class == "os-pkgs" {
			layer = "image"
		}
		for _, x := range r.Vulnerabilities {
			fixed, _, _ := strings.Cut(x.FixedVersion, ",")
			rep.Vulnerabilities = append(rep.Vulnerabilities, contract.Vulnerability{
				ID: x.VulnerabilityID, Package: x.PkgName, PURL: x.PkgIdentifier.PURL, Version: x.InstalledVersion,
				FixedIn: strings.TrimSpace(fixed), Severity: normSeverity(x.Severity), Layer: layer, URL: x.PrimaryURL,
			})
		}
	}
	return rep, nil
}

func normSeverity(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return "critical"
	case "high":
		return "high"
	case "medium", "moderate":
		return "medium"
	case "low", "negligible":
		return "low"
	}
	return "unknown"
}

func dedupVulns(in []contract.Vulnerability) []contract.Vulnerability {
	seen := map[string]bool{}
	out := make([]contract.Vulnerability, 0, len(in))
	for _, v := range in {
		k := v.ID + "\x00" + v.Package + "\x00" + v.Version
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, v)
	}
	return out
}

// Summarize conta le vulnerabilità per severità, una volta sola ogni CVE anche se sta in più pacchetti: vale la
// severità peggiore. Correggibile = in quella severità c'è almeno una versione corretta.
func Summarize(vs []contract.Vulnerability) contract.VulnSummary {
	rank := map[string]int{"low": 1, "medium": 2, "high": 3, "critical": 4}
	type worst struct {
		sev string
		fix bool
	}
	by := map[string]*worst{}
	for _, v := range vs {
		k := v.ID
		if k == "" {
			k = "\x00" + v.Package + "\x00" + v.Version
		}
		w := by[k]
		if w == nil || rank[v.Severity] > rank[w.sev] {
			w = &worst{sev: v.Severity}
			by[k] = w
		}
		w.fix = w.fix || v.Severity == w.sev && v.FixedIn != ""
	}
	var s contract.VulnSummary
	for _, w := range by {
		switch w.sev {
		case "critical":
			s.Critical++
			if w.fix {
				s.FixableCritical++
			}
		case "high":
			s.High++
			if w.fix {
				s.FixableHigh++
			}
		case "medium":
			s.Medium++
		case "low":
			s.Low++
		}
	}
	return s
}
