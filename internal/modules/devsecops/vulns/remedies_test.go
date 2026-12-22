package vulns

import (
	"testing"
	"time"

	"regia/internal/modules/devsecops/core"
)

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"4.1.5", "4.1.6", -1},
		{"4.1.10", "4.1.9", 1},
		{"v2.0.0", "2.0.0", 0},
		{"1.2", "1.2.0", 0},
		{"2.0.0-rc.1", "2.0.0", -1},
		{"1:2.3-1", "1:2.3-1", 0},
		{"1.0.0+build5", "1.0.0", 0},
	} {
		if got := core.CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d, atteso %d", c.a, c.b, got, c.want)
		}
	}
}

func TestTargetFor(t *testing.T) {
	for _, c := range []struct{ installed, fixed, want string }{
		{"4.1.4", "4.1.5", "4.1.5"},
		// Corretta su due linee: per chi sta sulla 1.x basta la 1.2.4, senza saltare di major.
		{"1.2.0", "1.2.4, 2.0.1", "1.2.4"},
		{"2.0.0", "1.2.4, 2.0.1", "2.0.1"},
		// Nessuna correzione sulla stessa linea: si salta alla più bassa delle successive.
		{"0.9.0", "1.0.2, 2.0.1", "1.0.2"},
		{"1.2.0", "2.3.0", "2.3.0"},
		{"4.1.4", "", ""},
		// Già oltre la correzione dichiarata (dato incoerente): si prende la più alta, senza inventare.
		{"5.0.0", "4.1.5", "4.1.5"},
		{"", "1.2.4, 2.0.1", "1.2.4"},
	} {
		if got := core.TargetFor(c.installed, c.fixed); got != c.want {
			t.Errorf("targetFor(%q, %q) = %q, atteso %q", c.installed, c.fixed, got, c.want)
		}
	}
}

func TestVersionJump(t *testing.T) {
	for _, c := range []struct {
		from, to, jump string
		unstable       bool
	}{
		{"4.1.4", "4.1.6", core.JumpPatch, false},
		{"4.1.4", "4.2.0", core.JumpMinor, false},
		{"4.1.4", "5.0.0", core.JumpMajor, false},
		{"0.9.1", "0.10.0", core.JumpMinor, true},
		{"abc", "1.0.0", core.JumpUnknown, false},
		{"", "1.0.0", core.JumpUnknown, false},
	} {
		j, u := core.VersionJump(c.from, c.to)
		if j != c.jump || u != c.unstable {
			t.Errorf("versionJump(%q, %q) = %s %v, atteso %s %v", c.from, c.to, j, u, c.jump, c.unstable)
		}
	}
}

func TestReleaseLink(t *testing.T) {
	for _, c := range []struct{ purl, target, url, kind string }{
		{"pkg:golang/github.com/go-jose/go-jose/v4@v4.1.4", "4.1.6", "https://github.com/go-jose/go-jose/releases", "releases"},
		{"pkg:golang/golang.org/x/net@v0.20.0", "0.23.0", "https://pkg.go.dev/golang.org/x/net", "package"},
		{"pkg:npm/%40scope/lib@1.0.0", "1.0.1", "https://www.npmjs.com/package/@scope/lib?activeTab=versions", "package"},
		{"pkg:pypi/requests@2.0.0", "2.31.0", "https://pypi.org/project/requests/2.31.0/", "package"},
		{"pkg:maven/org.apache.logging.log4j/log4j-core@2.14.0", "2.17.1", "https://central.sonatype.com/artifact/org.apache.logging.log4j/log4j-core/2.17.1", "package"},
	} {
		l := core.NewReleaseLink(c.purl, c.target)
		if l == nil || l.URL != c.url || l.Kind != c.kind {
			t.Errorf("releaseLink(%q) = %+v, atteso %s %s", c.purl, l, c.url, c.kind)
		}
	}
	for _, p := range []string{"", "pkg:generic/foo@1", "pkg:deb/debian/openssl@3", "https://x"} {
		if l := core.NewReleaseLink(p, "1"); l != nil {
			t.Errorf("releaseLink(%q) = %+v, atteso nil", p, l)
		}
	}
}

// Un solo intervento chiude più vulnerabilità: go-jose con due CVE (4.1.5 e 4.1.6) si porta
// alla 4.1.6; i pacchetti di sistema si correggono ricostruendo l'immagine; senza correzione si decide.
func TestGroupRemedies(t *testing.T) {
	now := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	soon, late := now.AddDate(0, 0, 5), now.AddDate(0, 0, -2)
	app, key, name := "app-1", "ORD", "Ordini"
	purl := "pkg:golang/github.com/go-jose/go-jose/v4@v4.1.4"
	rows := []RemedyRow{
		{ID: "f1", CVE: "CVE-1", Sev: "high", Pkg: "go-jose", Installed: "4.1.4", FixedIn: "4.1.5", Layer: "app", Due: &soon, ServiceID: "s1", Service: "orders", AppID: &app, AppKey: &key, App: &name, PURL: &purl},
		{ID: "f2", CVE: "CVE-2", Sev: "medium", Pkg: "go-jose", Installed: "4.1.4", FixedIn: "4.1.6", Layer: "app", Due: &late, ServiceID: "s1", Service: "orders", AppID: &app, AppKey: &key, App: &name, PURL: &purl},
		{ID: "f3", CVE: "CVE-3", Sev: "critical", Pkg: "busybox", Installed: "1.36", FixedIn: "1.36.1-r1", Layer: "image", ServiceID: "s1", Service: "orders"},
		{ID: "f4", CVE: "CVE-3", Sev: "critical", Pkg: "ssl_client", Installed: "1.36", FixedIn: "1.36.1-r1", Layer: "image", ServiceID: "s1", Service: "orders"},
		{ID: "f5", CVE: "CVE-4", Sev: "low", Pkg: "zlib", Installed: "1.2", Layer: "image", ServiceID: "s1", Service: "orders"},
		{ID: "f6", CVE: "CVE-5", Sev: "high", Pkg: "left-pad", Installed: "1.0.0", Layer: "app", ServiceID: "s2", Service: "web", KEV: true},
		{ID: "f7", CVE: "CVE-6", Sev: "high", Pkg: "go-jose", Installed: "4.1.4", FixedIn: "4.1.5", Layer: "app", ServiceID: "s2", Service: "web"},
	}
	items, total, withFix := GroupRemedies(rows, now)
	if total != 7 || withFix != 5 {
		t.Fatalf("totali: %d, %d", total, withFix)
	}
	by := map[string]Remedy{}
	for _, r := range items {
		by[r.Service+"|"+r.Kind+"|"+r.Package] = r
	}
	jose := by["orders|library|go-jose"]
	if jose.Findings != 2 || jose.CVECount != 2 || jose.Current != "4.1.4" || jose.Target != "4.1.6" || jose.Jump != core.JumpPatch || jose.MaxSeverity != "high" {
		t.Fatalf("go-jose: %+v", jose)
	}
	if jose.DueAt == nil || !jose.DueAt.Equal(late) || !jose.Overdue {
		t.Fatalf("scadenza più vicina del gruppo: %+v", jose.DueAt)
	}
	if jose.Release == nil || jose.Release.Kind != "releases" {
		t.Fatalf("note di rilascio: %+v", jose.Release)
	}
	img := by["orders|image|"]
	if img.Findings != 2 || img.CVECount != 1 || img.PackageCount != 2 || img.MaxSeverity != "critical" || img.Target != "" || img.Package != "" {
		t.Fatalf("immagine: %+v", img)
	}
	nofixImg := by["orders|no_fix|"]
	if nofixImg.Findings != 1 || nofixImg.Layer != "image" {
		t.Fatalf("senza correzione sull'immagine: %+v", nofixImg)
	}
	if lp := by["web|no_fix|left-pad"]; lp.Findings != 1 || !lp.KEV || lp.Target != "" {
		t.Fatalf("senza correzione: %+v", lp)
	}
	// Stesso pacchetto su un altro servizio: un altro intervento.
	if by["web|library|go-jose"].Findings != 1 || by["web|library|go-jose"].Target != "4.1.5" {
		t.Fatalf("go-jose su web: %+v", by["web|library|go-jose"])
	}
	// In testa il più grave; in fondo quelli da decidere.
	if items[0].Kind != RemedyImage || items[len(items)-1].Kind != RemedyNoFix {
		t.Fatalf("ordine: %s ... %s", items[0].Kind, items[len(items)-1].Kind)
	}
}

// La libreria standard di Go arriva come «go1.25.0»: il salto si classifica e l'obiettivo resta
// sulla linea più vicina che chiude la vulnerabilità.
func TestGoVersions(t *testing.T) {
	if got := core.TargetFor("go1.25.0", "1.25.5, 1.26.2, 1.27.4"); got != "1.25.5" {
		t.Fatalf("obiettivo per go1.25.0: %q", got)
	}
	if j, _ := core.VersionJump("go1.25.0", "1.25.5"); j != core.JumpPatch {
		t.Fatalf("salto da go1.25.0 a 1.25.5: %q", j)
	}
	if core.CompareVersions("go1.25.0", "1.24.9") <= 0 {
		t.Fatal("go1.25.0 deve stare sopra 1.24.9")
	}
}
