package devsecops

import "testing"

// La descrizione dell'avviso arriva dai report grezzi: grype la dà come description, trivy come
// Description (o, se manca, come Title); senza, il campo resta vuoto.
func TestParseScannerReportDescrizione(t *testing.T) {
	g, _, err := ParseScannerReport("", []byte(`{"matches":[
		{"vulnerability":{"id":"CVE-2026-1","severity":"High","description":"Overflow nel parser"},"artifact":{"name":"libx","version":"1","type":"npm"}},
		{"vulnerability":{"id":"CVE-2026-2","severity":"Low"},"artifact":{"name":"liby","version":"1","type":"npm"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if g[0].Summary != "Overflow nel parser" || g[1].Summary != "" {
		t.Fatalf("grype: %+v", g)
	}
	tv, _, err := ParseScannerReport("", []byte(`{"Results":[{"Class":"lang-pkgs","Vulnerabilities":[
		{"VulnerabilityID":"CVE-2026-3","PkgName":"a","InstalledVersion":"1","Severity":"HIGH","Title":"Titolo breve","Description":"Descrizione lunga"},
		{"VulnerabilityID":"CVE-2026-4","PkgName":"b","InstalledVersion":"1","Severity":"HIGH","Title":"Solo titolo"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if tv[0].Summary != "Descrizione lunga" || tv[1].Summary != "Solo titolo" {
		t.Fatalf("trivy: %+v", tv)
	}
	n, ok := normVuln(tv[0])
	if !ok || n.Summary != "Descrizione lunga" {
		t.Fatalf("normalizzazione: %+v", n)
	}
}
