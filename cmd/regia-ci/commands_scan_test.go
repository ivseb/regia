package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSBOM(t *testing.T) {
	p := nuova(t, nil, nil)
	f := scrivi(t, "sbom.cdx.json", `{"bomFormat":"CycloneDX","components":[]}`)
	if c := p.a.run([]string{"sbom", "--file", f}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/sboms")
	if c.Codifica != "gzip" {
		t.Errorf("serve gzip, trovato %q", c.Codifica)
	}
	if campo(t, c.Corpo, "format") != "regia.devsecops/v1" || campo(t, c.Corpo, "version") != "1.4.0" ||
		campo(t, c.Corpo, "service", "name") != "clienti-api" || campo(t, c.Corpo, "service", "provider") != "github" ||
		campo(t, c.Corpo, "document", "bomFormat") != "CycloneDX" {
		t.Errorf("corpo inatteso: %s", c.Grezzo)
	}
	if !strings.Contains(p.out.String(), "Regia: fatto") {
		t.Errorf("manca il riassunto: %s", p.out)
	}
}

func TestVuln(t *testing.T) {
	p := nuova(t, nil, nil)
	f := scrivi(t, "grype.json", `{"matches":[]}`)
	if c := p.a.run([]string{"vuln", "--file", f, "--environment", "prod", "--branch", "main"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/vuln-reports")
	if c.Codifica != "gzip" || campo(t, c.Corpo, "scanner") != "grype" || campo(t, c.Corpo, "environment") != "prod" ||
		campo(t, c.Corpo, "branch") != "main" || campo(t, c.Corpo, "scanned_at") != "2026-12-06T10:00:00Z" ||
		campo(t, c.Corpo, "report", "matches") == nil {
		t.Errorf("corpo inatteso: %s", c.Grezzo)
	}
}

func TestScan(t *testing.T) {
	p := nuova(t, nil, nil)
	var lanciati []string
	sbom := `{"components":[{"name":"express","version":"4.19.2"}]}`
	p.a.esegui = func(nome string, args ...string) error {
		lanciati = append(lanciati, nome+" "+strings.Join(args, " "))
		// scrive i file che i veri programmi produrrebbero
		for _, s := range args {
			if i := strings.Index(s, "cyclonedx-json="); i >= 0 {
				_ = os.WriteFile(s[i+len("cyclonedx-json="):], []byte(sbom), 0o600)
			}
		}
		for i, s := range args {
			if s == "--file" {
				_ = os.WriteFile(args[i+1], []byte(`{"matches":[]}`), 0o600)
			}
		}
		return nil
	}
	if c := p.a.run([]string{"scan", "--image", "registry.it:5000/clienti-api", "--digest", "sha256:" + strings.Repeat("a", 64)}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	if len(lanciati) != 2 || !strings.HasPrefix(lanciati[0], "syft scan registry:registry.it:5000/clienti-api:1.4.0 -o cyclonedx-json=") ||
		!strings.HasPrefix(lanciati[1], "grype sbom:") || !strings.Contains(lanciati[1], "-o json --file ") {
		t.Errorf("comandi lanciati: %q", lanciati)
	}
	if len(p.chiam) != 2 || p.chiam[0].Percorso != "/api/v1/devsecops/sboms" || p.chiam[1].Percorso != "/api/v1/devsecops/vuln-reports" {
		t.Errorf("invii: %+v", p.chiam)
	}

	for _, ch := range p.chiam {
		if campo(t, ch.Corpo, "digest") != "sha256:"+strings.Repeat("a", 64) {
			t.Fatal("impronta persa")
		}
	}
	// Un SBOM senza componenti (cartella non arrivata nel contenitore) non si invia: direbbe «0 vulnerabilità».
	sbom = `{"components":[]}`
	p.chiam = nil
	if c := p.a.run([]string{"scan", "--dir", "."}); c != 2 || len(p.chiam) != 0 || !strings.Contains(p.tutto(), "--allow-empty") {
		t.Errorf("SBOM vuoto: uscita %d, invii %d: %s", c, len(p.chiam), p.tutto())
	}
	if c := p.a.run([]string{"scan", "--dir", ".", "--allow-empty"}); c != 0 || len(p.chiam) != 2 {
		t.Errorf("SBOM vuoto con --allow-empty: uscita %d, invii %d: %s", c, len(p.chiam), p.tutto())
	}
}

func TestScanWithoutTools(t *testing.T) {
	p := nuova(t, nil, nil)
	p.a.cerca = func(n string) (string, error) { return "", errors.New("assente") }
	if c := p.a.run([]string{"scan", "--dir", "."}); c != 2 {
		t.Fatalf("uscita %d", c)
	}
	if !strings.Contains(p.err.String(), "ghcr.io/ivseb/regia-ci") || len(p.chiam) != 0 {
		t.Errorf("messaggio: %s", p.err)
	}
}

func TestHaTag(t *testing.T) {
	for img, want := range map[string]bool{"app": false, "app:1": true, "localhost:5000/app": false, "reg.it/a/b@sha256:ab": true} {
		if haTag(img) != want {
			t.Errorf("haTag(%q) != %v", img, want)
		}
	}
}

// Con --sbom la SBOM è già pronta: syft non si lancia, grype sì, e si inviano entrambe.
func TestScanSBOMReady(t *testing.T) {
	p := nuova(t, nil, nil)
	file := filepath.Join(t.TempDir(), "app.cdx.json")
	if err := os.WriteFile(file, []byte(`{"bomFormat":"CycloneDX","components":[{"name":"gitea","version":"1.22.0"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var lanciati []string
	p.a.cerca = func(n string) (string, error) {
		if n == "syft" {
			return "", errors.New("assente")
		}
		return n, nil
	}
	p.a.esegui = func(nome string, args ...string) error {
		lanciati = append(lanciati, nome+" "+strings.Join(args, " "))
		for i, s := range args {
			if s == "--file" {
				_ = os.WriteFile(args[i+1], []byte(`{"matches":[]}`), 0o600)
			}
		}
		return nil
	}
	if c := p.a.run([]string{"scan", "--sbom", file}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	if len(lanciati) != 1 || !strings.HasPrefix(lanciati[0], "grype sbom:"+file) {
		t.Errorf("comandi lanciati: %q", lanciati)
	}
	if len(p.chiam) != 2 || p.chiam[0].Percorso != "/api/v1/devsecops/sboms" || p.chiam[1].Percorso != "/api/v1/devsecops/vuln-reports" {
		t.Errorf("invii: %+v", p.chiam)
	}
}
