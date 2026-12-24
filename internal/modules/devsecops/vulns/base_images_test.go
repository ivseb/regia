package vulns

import (
	"testing"

	"regia/internal/modules/devsecops/contract"
)

func TestBaseImagesExplainOrAdd(t *testing.T) {
	vuln := func(id, pkg string) contract.Vulnerability {
		return contract.Vulnerability{ID: id, Package: pkg, Version: "1.0"}
	}
	report := func(includes bool) contract.VulnReport {
		return contract.VulnReport{IncludesImage: includes, Vulnerabilities: []contract.Vulnerability{vuln("CVE-1", "musl"), vuln("CVE-2", "express")},
			BaseImages: []contract.BaseImage{{Image: "node:24", File: "Dockerfile", Vulnerabilities: []contract.Vulnerability{vuln("CVE-1", "musl"), vuln("CVE-3", "zlib")}}}}
	}
	images := func(r contract.VulnReport) map[string]string {
		if err := addBaseImages(&r); err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, v := range r.Vulnerabilities {
			out[v.ID] = v.Image
		}
		return out
	}
	apart := images(report(false))
	if len(apart) != 3 || apart["CVE-1"] != "node:24" || apart["CVE-2"] != "" || apart["CVE-3"] != "node:24" {
		t.Errorf("immagine analizzata solo a parte: %v", apart)
	}
	// CVE-3 non c'è nell'immagine costruita: la costruzione l'ha già aggiornata.
	built := images(report(true))
	if len(built) != 2 || built["CVE-1"] != "node:24" || built["CVE-2"] != "" {
		t.Errorf("immagine costruita già analizzata: %v", built)
	}
}
