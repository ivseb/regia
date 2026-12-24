package checkmarx

import (
	"testing"
	"time"

	"regia/internal/platform/xlsx"
)

func TestLibrary(t *testing.T) {
	for in, want := range map[string][3]string{
		"Npm-es6-promise-4.2.8":                {"es6-promise", "4.2.8", "pkg:npm/es6-promise@4.2.8"},
		"Npm-@acme/core-2.0.0-beta.1":          {"@acme/core", "2.0.0-beta.1", "pkg:npm/%40acme/core@2.0.0-beta.1"},
		"Maven-org.acme:web-kit-5.3.1.RELEASE": {"org.acme:web-kit", "5.3.1.RELEASE", "pkg:maven/org.acme/web-kit@5.3.1.RELEASE"},
		"Python-Acme-2024a":                    {"Acme", "2024a", "pkg:pypi/Acme@2024a"},
		"Ios-Thing-1.0.0":                      {"Thing", "1.0.0", ""},
	} {
		if v := library(in); v.Package != want[0] || v.Version != want[1] || v.PURL != want[2] {
			t.Errorf("%s: %q %q %q", in, v.Package, v.Version, v.PURL)
		}
	}
}

func TestSheets(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	common := []string{"Progetto", "Branch", "Data scansione", "Severity", "Stato", "Status", "Descrizione", "ID risultato"}
	row := func(project, branch, date, severity string, more ...string) []string {
		return append([]string{project, branch, date, severity, "TO_VERIFY", "NEW", "Testo [Taken from KICS]", "x1"}, more...)
	}
	sheets := []xlsx.Sheet{
		{Name: "Librerie", Rows: [][]string{append(common, "Pacchetto", "CVE", "Versione consigliata"),
			row("shop/web", "main", "46335.5", "HIGH", "Npm-lib-1.0.0", "CVE-2026-1", "1.0.1"), row("", "main", "", "HIGH", "Npm-lib-1.0.0", "CVE-2026-1"), row("shop/web", "main", "46335.5", "LOW", "Npm-lib-1.0.0", "")}},
		{Name: "Immagini", Rows: [][]string{append(common, "Immagine", "Tag", "File immagine", "Pacchetto", "Versione", "CVE"),
			row("shop/web", "main", "46334", "CRITICAL", "node", "24-alpine", "Dockerfile", "musl", "1.2.5", "CVE-2026-2")}},
		{Name: "Configurazioni", Rows: [][]string{append(common, "Query", "File", "Riga", "Valore atteso", "Valore attuale"),
			row("shop/api", "production", "46335", "HIGH", "Passwords And Secrets", "/Dockerfile", "24", "niente", "PWD=valore-segreto"),
			row("shop/api", "production", "46335", "HIGH", "Missing User", "/Dockerfile", "1", "USER", "niente"), row("shop/api", "production", "46335", "HIGH", "Missing User", "/Dockerfile", "9", "USER", "niente")}},
		{Name: "Note", Rows: [][]string{{"Appunti"}, {"a mano"}}},
	}
	got, problems := Sheets(sheets, time.UTC, now)
	if len(got) != 2 || len(problems) != 2 || problems[0] != (Problem{"Librerie", "skipped_rows", 2}) || problems[1].Code != "unknown_sheet" {
		t.Fatalf("consegne %d, problemi %+v", len(got), problems)
	}
	web, api := got[0], got[1]
	if web.ScannedAt.Format(time.DateTime) != "2026-11-09 12:00:00" || len(web.Reports()) != 2 || len(web.Scans()) != 0 {
		t.Errorf("web: %v, %d analisi", web.ScannedAt, len(web.Reports()))
	}
	if v := web.Vulnerabilities[Containers][0]; v.Image != "node:24-alpine" || v.ImageFile != "Dockerfile" || v.Summary != "Testo" || v.ToolState != "" {
		t.Errorf("immagine: %+v", v)
	}
	f := api.Findings[Config]
	if len(f) != 3 || f[0].Actual != "" || f[0].Expected != "" || f[1].Actual != "niente" || f[1].File != "Dockerfile" {
		t.Errorf("configurazioni: %+v", f)
	}
	// Lo stesso identificativo su due righe dello stesso file: due punti, due impronte.
	if f[1].Fingerprint == f[2].Fingerprint {
		t.Errorf("impronte uguali: %q", f[1].Fingerprint)
	}
}
