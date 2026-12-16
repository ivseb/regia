package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const segreto = "myt_segretissimo_123"

// chiamata è ciò che il server finto ha ricevuto.
type chiamata struct {
	Metodo, Percorso, Query, Auth, Codifica, Tipo string
	Corpo                                         map[string]any
	Grezzo                                        []byte
}

type prova struct {
	a      *app
	out    *bytes.Buffer
	err    *bytes.Buffer
	chiam  []chiamata
	server *httptest.Server
}

// nuova prepara un'app con l'ambiente di GitHub Actions su un tag e un server finto che
// risponde con `risp` (stato e corpo).
func nuova(t *testing.T, extra map[string]string, risp func(n int, c chiamata) (int, string)) *prova {
	t.Helper()
	p := &prova{out: &bytes.Buffer{}, err: &bytes.Buffer{}}
	var n int32
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var corpo io.Reader = r.Body
		if r.Header.Get("Content-Encoding") == "gzip" {
			gz, e := gzip.NewReader(r.Body)
			if e != nil {
				t.Errorf("gzip non valido: %v", e)
				return
			}
			corpo = gz
		}
		raw, _ := io.ReadAll(corpo)
		c := chiamata{Metodo: r.Method, Percorso: r.URL.Path, Query: r.URL.RawQuery, Auth: r.Header.Get("Authorization"),
			Codifica: r.Header.Get("Content-Encoding"), Tipo: r.Header.Get("Content-Type"), Grezzo: raw}
		_ = json.Unmarshal(raw, &c.Corpo)
		p.chiam = append(p.chiam, c)
		stato, body := 202, `{"result":{"summary":"fatto"}}`
		if risp != nil {
			stato, body = risp(int(atomic.AddInt32(&n, 1)), c)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(stato)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(p.server.Close)
	env := map[string]string{
		"REGIA_URL": p.server.URL, "REGIA_TOKEN": segreto,
		"GITHUB_ACTIONS": "true", "GITHUB_REPOSITORY": "ivseb/clienti-api", "GITHUB_SHA": "0123456789abcdef0123",
		"GITHUB_REF_TYPE": "tag", "GITHUB_REF_NAME": "v1.4.0", "GITHUB_SERVER_URL": "https://github.com", "GITHUB_RUN_ID": "99",
	}
	for k, v := range extra {
		env[k] = v
	}
	p.a = &app{out: p.out, err: p.err, env: envDa(env), git: func(...string) (string, error) { return "", errors.New("no") },
		http: p.server.Client(), attese: []time.Duration{0, 0}, ora: func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) },
		esegui: func(string, ...string) error { return nil }, cerca: func(string) (string, error) { return "/bin/x", nil }}
	return p
}

func (p *prova) tutto() string { return p.out.String() + p.err.String() }

func (p *prova) uno(t *testing.T) chiamata {
	t.Helper()
	if len(p.chiam) != 1 {
		t.Fatalf("chiamate attese 1, ricevute %d", len(p.chiam))
	}
	return p.chiam[0]
}

func controlla(t *testing.T, c chiamata, percorso string) {
	t.Helper()
	if c.Metodo != "POST" || c.Percorso != percorso {
		t.Errorf("%s %s, atteso POST %s", c.Metodo, c.Percorso, percorso)
	}
	if c.Auth != "Bearer "+segreto {
		t.Errorf("Authorization = %q", c.Auth)
	}
}

func campo(t *testing.T, m map[string]any, chiavi ...string) any {
	t.Helper()
	var cur any = m
	for _, k := range chiavi {
		mm, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("manca %v", chiavi)
		}
		cur = mm[k]
	}
	return cur
}

func scrivi(t *testing.T, nome, contenuto string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), nome)
	if err := os.WriteFile(f, []byte(contenuto), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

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

func TestScanSenzaStrumenti(t *testing.T) {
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

func TestCheck(t *testing.T) {
	p := nuova(t, nil, nil)
	if c := p.a.run([]string{"check", "--name", "test", "--outcome", "failed", "--url", "https://ci/job/1", "--duration-ms", "5200"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/check-runs")
	if c.Corpo["duration_ms"] != float64(5200) || campo(t, c.Corpo, "verdict") != "failed" || campo(t, c.Corpo, "commit") != "0123456789abcdef0123" ||
		campo(t, c.Corpo, "run_id") != "99" || campo(t, c.Corpo, "ref") != "v1.4.0" {
		t.Errorf("corpo: %s", c.Grezzo)
	}
	chk := c.Corpo["checks"].([]any)[0].(map[string]any)
	if chk["name"] != "test" || chk["outcome"] != "failed" || chk["mode"] != "block" || chk["url"] != "https://ci/job/1" {
		t.Errorf("controllo: %v", chk)
	}
}

func TestRelease(t *testing.T) {
	p := nuova(t, nil, nil)
	note := scrivi(t, "note.md", "\n## Novità del 1.4\n- altro\n")
	if c := p.a.run([]string{"release", "--environment", "prod", "--change", "CHG0045120", "--notes-file", note}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/releases")
	if campo(t, c.Corpo, "environment") != "prod" || campo(t, c.Corpo, "version") != "1.4.0" || campo(t, c.Corpo, "change_number") != "CHG0045120" ||
		campo(t, c.Corpo, "change_title") != "Novità del 1.4" || campo(t, c.Corpo, "at") != "2026-12-06T10:00:00Z" {
		t.Errorf("corpo: %s", c.Grezzo)
	}
}

func TestDeploy(t *testing.T) {
	p := nuova(t, map[string]string{"REGIA_ENVIRONMENT": "demo"}, nil)
	if c := p.a.run([]string{"deploy", "--status", "failed"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/deployments")
	if campo(t, c.Corpo, "source") != "deploy" || campo(t, c.Corpo, "status") != "failed" || campo(t, c.Corpo, "environment") != "demo" ||
		campo(t, c.Corpo, "external_ref") != "https://github.com/ivseb/clienti-api/actions/runs/99#demo" {
		t.Errorf("corpo: %s", c.Grezzo)
	}
	// il flag vince sull'ambiente
	p2 := nuova(t, map[string]string{"REGIA_ENVIRONMENT": "demo"}, nil)
	p2.a.run([]string{"deploy", "--environment", "prod"})
	if got := campo(t, p2.uno(t).Corpo, "external_ref"); !strings.HasSuffix(got.(string), "#prod") {
		t.Errorf("external_ref = %v", got)
	}
}

// deploy con l'indirizzo, il change e l'approvazione dell'arrivo.
func TestDeployAutorizzato(t *testing.T) {
	p := nuova(t, nil, nil)
	if c := p.a.run([]string{"deploy", "--environment", "prod", "--address", "https://clienti.example", "--change", "CHG1", "--approved-by", "Bruno", "--approved-at", "2026-12-07T10:00:00Z"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	if campo(t, c.Corpo, "url") != "https://clienti.example" || campo(t, c.Corpo, "change_number") != "CHG1" || campo(t, c.Corpo, "approved_by") != "Bruno" ||
		campo(t, c.Corpo, "approved_at") != "2026-12-07T10:00:00Z" || strings.Contains(string(c.Grezzo), "requested_by") {
		t.Errorf("corpo: %s", c.Grezzo)
	}
}

// deploy --ref: il riferimento lo sceglie chi chiama, con l'ambiente in fondo.
func TestDeployConRef(t *testing.T) {
	p := nuova(t, map[string]string{"REGIA_ENVIRONMENT": "prod"}, nil)
	if c := p.a.run([]string{"deploy", "--ref", "casa-infra@abc123"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	if got := campo(t, p.uno(t).Corpo, "external_ref"); got != "casa-infra@abc123#prod" {
		t.Errorf("external_ref = %v", got)
	}
}

func TestDeploySenzaAmbiente(t *testing.T) {
	p := nuova(t, nil, nil)
	if c := p.a.run([]string{"deploy"}); c != 2 || len(p.chiam) != 0 {
		t.Errorf("uscita %d, chiamate %d", c, len(p.chiam))
	}
}

func TestGate(t *testing.T) {
	casi := []struct {
		nome   string
		stato  int
		corpo  string
		uscita int
		stampa string
	}{
		{"pass", 200, `{"result":"pass","summary":"Via libera.","reasons":[]}`, 0, "Gate: pass — Via libera."},
		{"warn", 200, `{"result":"warn","summary":"Con avvisi.","reasons":[{"label":"Controlli","status":"warn","message":"manca sonar"}]}`, 0, "Controlli: manca sonar"},
		{"fail", 409, `{"result":"fail","summary":"Bloccato.","reasons":[{"label":"Vulnerabilità","status":"fail","message":"1 CVE critica"}]}`, 1, "Vulnerabilità: 1 CVE critica"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuova(t, map[string]string{"REGIA_APPLICATION": "API-CLI"}, func(int, chiamata) (int, string) { return c.stato, c.corpo })
			if u := p.a.run([]string{"gate", "--environment", "prod", "--change", "CHG1"}); u != c.uscita {
				t.Fatalf("uscita %d, attesa %d: %s", u, c.uscita, p.tutto())
			}
			if !strings.Contains(p.out.String(), c.stampa) {
				t.Errorf("uscita senza %q: %s", c.stampa, p.out)
			}
			ch := p.uno(t)
			controlla(t, ch, "/api/v1/devsecops/gate")
			if campo(t, ch.Corpo, "environment") != "prod" || campo(t, ch.Corpo, "change") != "CHG1" || campo(t, ch.Corpo, "application") != "API-CLI" ||
				campo(t, ch.Corpo, "service") != "clienti-api" || campo(t, ch.Corpo, "version") != "1.4.0" {
				t.Errorf("corpo: %s", ch.Grezzo)
			}
		})
	}
}

func TestGateErrore403(t *testing.T) {
	p := nuova(t, nil, func(int, chiamata) (int, string) {
		return 403, `{"code":"auth.forbidden","detail":"permesso mancante","status":403}`
	})
	if u := p.a.run([]string{"gate", "--environment", "prod"}); u != 2 {
		t.Fatalf("uscita %d", u)
	}
	e := p.err.String()
	if !strings.Contains(e, "403") || !strings.Contains(e, "auth.forbidden") || !strings.Contains(e, "permesso mancante") || !strings.Contains(e, "devsecops.gate") {
		t.Errorf("errore: %s", e)
	}
}

func TestErrore401ESuggerimento(t *testing.T) {
	p := nuova(t, nil, func(int, chiamata) (int, string) {
		return 401, `{"code":"auth.invalid_token","detail":"token non valido"}`
	})
	f := scrivi(t, "s.json", `{}`)
	if u := p.a.run([]string{"sbom", "--file", f}); u != 2 {
		t.Fatalf("uscita %d", u)
	}
	if !strings.Contains(p.err.String(), "auth.invalid_token") || !strings.Contains(p.err.String(), "REGIA_TOKEN") || len(p.chiam) != 1 {
		t.Errorf("errore: %s (chiamate %d)", p.err, len(p.chiam))
	}
}

func TestJUnit(t *testing.T) {
	p := nuova(t, map[string]string{"REGIA_APPLICATION": "API-CLI"}, func(int, chiamata) (int, string) {
		return 202, `{"cycle":{"name":"Automatici · 1.4.0 · ci"},"tests":10,"passed":9,"failed":1}`
	})
	xml := `<testsuites><testsuite name="a" tests="1"><testcase classname="x" name="y"/></testsuite></testsuites>`
	f := scrivi(t, "junit.xml", xml)
	if u := p.a.run([]string{"junit", "--file", f, "--environment", "ci", "--change", "CHG 1"}); u != 0 {
		t.Fatalf("uscita %d: %s", u, p.tutto())
	}
	c := p.uno(t)
	if c.Percorso != "/api/v1/testing/junit" || c.Tipo != "application/xml" || c.Auth != "Bearer "+segreto || string(c.Grezzo) != xml {
		t.Errorf("chiamata: %+v", c)
	}
	for _, w := range []string{"application=API-CLI", "version=1.4.0", "environment=ci", "change=CHG%201"} {
		if !strings.Contains(c.Query, w) {
			t.Errorf("query %q senza %q", c.Query, w)
		}
	}
	if !strings.Contains(p.out.String(), "10 test (9 superati, 1 falliti)") {
		t.Errorf("riassunto: %s", p.out)
	}
}

func TestJUnitSenzaApplicazione(t *testing.T) {
	p := nuova(t, nil, nil)
	f := scrivi(t, "junit.xml", "<testsuite/>")
	if u := p.a.run([]string{"junit", "--file", f}); u != 2 || len(p.chiam) != 0 {
		t.Errorf("uscita %d, chiamate %d", u, len(p.chiam))
	}
}

func TestCommits(t *testing.T) {
	p := nuova(t, nil, nil)
	var argomenti []string
	p.a.git = func(a ...string) (string, error) {
		argomenti = a
		return "aaa\x1fMaria Rossi\x1f2026-12-01T10:00:00+01:00\x1fHL-12 prima cosa\n\ncorpo\n\x1e\nbbb\x1fLuca\x1f2026-12-02T09:00:00Z\x1fsecondo\n\x1e", nil
	}
	if u := p.a.run([]string{"commits", "--since", "v1.3.0"}); u != 0 {
		t.Fatalf("uscita %d: %s", u, p.tutto())
	}
	if argomenti[len(argomenti)-1] != "v1.3.0..HEAD" {
		t.Errorf("git %q", argomenti)
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/commits")
	cs := c.Corpo["commits"].([]any)
	if len(cs) != 2 {
		t.Fatalf("commit: %s", c.Grezzo)
	}
	primo := cs[0].(map[string]any)
	if primo["sha"] != "aaa" || primo["author"] != "Maria Rossi" || primo["message"] != "HL-12 prima cosa\n\ncorpo" ||
		primo["url"] != "https://github.com/ivseb/clienti-api/commit/aaa" {
		t.Errorf("primo: %v", primo)
	}
}

func TestCommitsSenzaGit(t *testing.T) {
	p := nuova(t, nil, nil)
	p.a.git = func(...string) (string, error) { return "", errors.New("git: not found") }
	if u := p.a.run([]string{"commits"}); u != 2 || !strings.Contains(p.err.String(), "git") {
		t.Errorf("uscita %d: %s", u, p.err)
	}
}

func TestOpStatus(t *testing.T) {
	p := nuova(t, map[string]string{"REGIA_OPERATION": "OP-12"}, func(int, chiamata) (int, string) { return 200, `{"key":"OP-12"}` })
	if u := p.a.run([]string{"op-status", "--status", "succeeded"}); u != 0 {
		t.Fatalf("uscita %d: %s", u, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/ops/requests/OP-12/status")
	if campo(t, c.Corpo, "status") != "succeeded" || campo(t, c.Corpo, "url") != "https://github.com/ivseb/clienti-api/actions/runs/99" {
		t.Errorf("corpo: %s", c.Grezzo)
	}
}

func TestOpStatusSenzaOperazione(t *testing.T) {
	p := nuova(t, nil, nil)
	if u := p.a.run([]string{"op-status", "--status", "running"}); u != 0 || len(p.chiam) != 0 {
		t.Errorf("uscita %d, chiamate %d", u, len(p.chiam))
	}
}

func TestRitentativiSu503(t *testing.T) {
	p := nuova(t, nil, func(n int, _ chiamata) (int, string) {
		if n < 3 {
			return 503, `{"detail":"giù"}`
		}
		return 202, `{"result":{"summary":"ok al terzo"}}`
	})
	if u := p.a.run([]string{"deploy", "--environment", "prod"}); u != 0 {
		t.Fatalf("uscita %d: %s", u, p.tutto())
	}
	if len(p.chiam) != 3 || !strings.Contains(p.out.String(), "ok al terzo") {
		t.Errorf("chiamate %d, uscita %s", len(p.chiam), p.out)
	}
}

func TestNessunRitentativoSu4xx(t *testing.T) {
	p := nuova(t, nil, func(int, chiamata) (int, string) { return 422, `{"code":"validation.x","detail":"no"}` })
	if u := p.a.run([]string{"deploy", "--environment", "prod"}); u != 2 || len(p.chiam) != 1 {
		t.Errorf("uscita %d, chiamate %d", u, len(p.chiam))
	}
}

func TestRitentativiEsauriti(t *testing.T) {
	p := nuova(t, nil, func(int, chiamata) (int, string) { return 503, `{}` })
	if u := p.a.run([]string{"deploy", "--environment", "prod"}); u != 2 || len(p.chiam) != 3 {
		t.Errorf("uscita %d, chiamate %d", u, len(p.chiam))
	}
}

func TestDryRun(t *testing.T) {
	p := nuova(t, map[string]string{"REGIA_URL": "https://regia.finta.it"}, nil)
	if u := p.a.run([]string{"--dry-run", "deploy", "--environment", "prod"}); u != 0 {
		t.Fatalf("uscita %d: %s", u, p.tutto())
	}
	if len(p.chiam) != 0 {
		t.Errorf("dry-run ha chiamato Regia")
	}
	o := p.out.String()
	if !strings.Contains(o, "POST https://regia.finta.it/api/v1/devsecops/deployments") || !strings.Contains(o, `"source":"deploy"`) ||
		!strings.Contains(o, "#prod") {
		t.Errorf("uscita: %s", o)
	}
	// anche dopo il comando, e il corpo grande si tronca
	p2 := nuova(t, nil, nil)
	f := scrivi(t, "s.json", `{"x":"`+strings.Repeat("a", 5000)+`"}`)
	if u := p2.a.run([]string{"sbom", "--file", f, "--dry-run"}); u != 0 || len(p2.chiam) != 0 {
		t.Fatalf("uscita %d, chiamate %d", u, len(p2.chiam))
	}
	if !strings.Contains(p2.out.String(), "troncato") || p2.out.Len() > 2600 {
		t.Errorf("corpo non troncato (%d byte)", p2.out.Len())
	}
}

func TestIlTokenNonCompareMai(t *testing.T) {
	// info (anche --json), dry-run, aiuto ed errori di rete: il token non deve mai uscire.
	p := nuova(t, nil, nil)
	p.a.run([]string{"info"})
	p.a.run([]string{"info", "--json"})
	p.a.run([]string{"--dry-run", "deploy", "--environment", "prod"})
	p.a.run([]string{"help"})
	p.a.run([]string{"deploy", "--environment", "prod", "--regia-url", "http://127.0.0.1:1/" + segreto})
	if strings.Contains(p.tutto(), segreto) {
		t.Errorf("il token è comparso nell'uscita:\n%s", p.tutto())
	}
	if !strings.Contains(p.out.String(), "impostato") {
		t.Errorf("info dovrebbe dire che il token c'è")
	}
	// un token passato da flag non esiste
	if u := p.a.run([]string{"--token", "x", "info"}); u != 2 {
		t.Errorf("--token dovrebbe essere rifiutato (uscita %d)", u)
	}
}

func TestInfo(t *testing.T) {
	p := nuova(t, nil, nil)
	if u := p.a.run([]string{"info"}); u != 0 {
		t.Fatalf("uscita %d", u)
	}
	for _, w := range []string{"github-actions", "ivseb/clienti-api", "clienti-api", "1.4.0", "0123456789abcdef0123", "v1.4.0", "actions/runs/99"} {
		if !strings.Contains(p.out.String(), w) {
			t.Errorf("info senza %q:\n%s", w, p.out)
		}
	}
	if len(p.chiam) != 0 {
		t.Errorf("info ha chiamato la rete")
	}
	p.out.Reset()
	p.a.run([]string{"info", "--json"})
	var m map[string]any
	if err := json.Unmarshal(p.out.Bytes(), &m); err != nil || m["versione"] != "1.4.0" || m["servizio"] != "clienti-api" {
		t.Errorf("json: %v %s", err, p.out)
	}
}

func TestFlagVincono(t *testing.T) {
	p := nuova(t, map[string]string{"REGIA_SERVICE": "da-ambiente", "REGIA_VERSION": "9.9.9"}, nil)
	f := scrivi(t, "s.json", `{}`)
	p.a.run([]string{"sbom", "--file", f, "--service", "da-flag", "--version-id", "2.0.0"})
	c := p.uno(t)
	if campo(t, c.Corpo, "service", "name") != "da-flag" || campo(t, c.Corpo, "version") != "2.0.0" {
		t.Errorf("corpo: %s", c.Grezzo)
	}
	p2 := nuova(t, map[string]string{"REGIA_SERVICE": "da-ambiente", "REGIA_VERSION": "9.9.9"}, nil)
	p2.a.run([]string{"sbom", "--file", f})
	if c := p2.uno(t); campo(t, c.Corpo, "service", "name") != "da-ambiente" || campo(t, c.Corpo, "version") != "9.9.9" {
		t.Errorf("corpo: %s", c.Grezzo)
	}
}

func TestSenzaTokenOUrl(t *testing.T) {
	p := nuova(t, map[string]string{"REGIA_TOKEN": ""}, nil)
	if u := p.a.run([]string{"deploy", "--environment", "prod"}); u != 2 || !strings.Contains(p.err.String(), "REGIA_TOKEN") {
		t.Errorf("uscita %d: %s", u, p.err)
	}
}

func TestAiutoEVersione(t *testing.T) {
	p := nuova(t, nil, nil)
	for _, a := range [][]string{{"help"}, {"-h"}, {"--help"}} {
		p.out.Reset()
		if u := p.a.run(a); u != 0 || !strings.Contains(p.out.String(), "Esempio") {
			t.Errorf("%v: uscita %d", a, u)
		}
	}
	p.out.Reset()
	if u := p.a.run([]string{"version"}); u != 0 || !strings.HasPrefix(p.out.String(), "regia-ci ") {
		t.Errorf("version: %s", p.out)
	}
	if u := p.a.run([]string{"boh"}); u != 2 {
		t.Errorf("comando sconosciuto: uscita %d", u)
	}
}

// Con --sbom la SBOM è già pronta: syft non si lancia, grype sì, e si inviano entrambe.
func TestScanSBOMPronta(t *testing.T) {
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

// inventory manda l'elenco completo dei servizi; un elenco vuoto non si invia.
func TestInventory(t *testing.T) {
	p := nuova(t, nil, func(n int, c chiamata) (int, string) {
		return 200, `{"source":"casa-infra","declared":2,"created":["casa-gitea"],"restored":[],"archived":["casa-monitoring"]}`
	})
	dir := t.TempDir()
	elenco := filepath.Join(dir, "elenco.tsv")
	_ = os.WriteFile(elenco, []byte("# servizio\tversione\ncasa-gitea\t28.4.0\n\ncasa-traefik\t3.8.0\ncasa-gitea\t28.4.0\n"), 0o600)
	if c := p.a.run([]string{"inventory", "--source", "casa-infra", "--file", elenco}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/service-inventories")
	servizi, _ := c.Corpo["services"].([]any)
	if campo(t, c.Corpo, "source") != "casa-infra" || len(servizi) != 2 || servizi[1].(map[string]any)["name"] != "casa-traefik" {
		t.Errorf("corpo: %v", c.Corpo)
	}
	if !strings.Contains(p.out.String(), "archiviati perché non più dichiarati: casa-monitoring") || !strings.Contains(p.out.String(), "nuovi: casa-gitea") {
		t.Errorf("uscita: %s", p.out)
	}

	q := nuova(t, nil, nil)
	vuoto := filepath.Join(dir, "vuoto.tsv")
	_ = os.WriteFile(vuoto, []byte("# niente\n\n"), 0o600)
	if c := q.a.run([]string{"inventory", "--source", "casa-infra", "--file", vuoto}); c != 2 || len(q.chiam) != 0 {
		t.Fatalf("elenco vuoto: uscita %d, invii %d", c, len(q.chiam))
	}
}

// inventory con --create-applications: il titolo (4ª colonna) e il codice (5ª) dell'applicazione vanno nel corpo.
func TestInventoryApplicazioni(t *testing.T) {
	p := nuova(t, nil, func(n int, c chiamata) (int, string) {
		return 200, `{"source":"casa-infra","declared":2,"created":[],"restored":[],"archived":[],"applications_created":["Gitea"],"applications_retired":["Frigate"],"applications_restored":[]}`
	})
	dir := t.TempDir()
	elenco := filepath.Join(dir, "elenco.tsv")
	_ = os.WriteFile(elenco, []byte("casa-gitea\t28.4.0\t120\tGitea\tAPP-GITEA\ncasa-traefik\t3.8.0\t80\n"), 0o600)
	if c := p.a.run([]string{"inventory", "--source", "casa-infra", "--file", elenco, "--create-applications", "--origin", "third_party"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	servizi, _ := c.Corpo["services"].([]any)
	if c.Corpo["create_applications"] != true || c.Corpo["origin"] != "third_party" || len(servizi) != 2 {
		t.Fatalf("corpo: %v", c.Corpo)
	}
	g, tr := servizi[0].(map[string]any), servizi[1].(map[string]any)
	if g["application_name"] != "Gitea" || g["application"] != "APP-GITEA" || tr["application_name"] != nil || tr["application"] != nil {
		t.Errorf("applicazioni dei servizi: %v %v", g, tr)
	}
	if !strings.Contains(p.out.String(), "applicazioni create: Gitea") || !strings.Contains(p.out.String(), "applicazioni ritirate (senza più servizi): Frigate") {
		t.Errorf("uscita: %s", p.out)
	}

	// Senza --create-applications le colonne dell'applicazione si ignorano e --origin da solo è un errore.
	q := nuova(t, nil, nil)
	if c := q.a.run([]string{"inventory", "--source", "casa-infra", "--file", elenco, "--origin", "third_party"}); c != 2 || len(q.chiam) != 0 {
		t.Fatalf("--origin senza --create-applications: uscita %d, invii %d", c, len(q.chiam))
	}
	r := nuova(t, nil, func(n int, c chiamata) (int, string) { return 200, `{"declared":2}` })
	if c := r.a.run([]string{"inventory", "--source", "casa-infra", "--file", elenco}); c != 0 {
		t.Fatalf("uscita %d: %s", c, r.tutto())
	}
	if cc := r.uno(t); cc.Corpo["create_applications"] != nil || cc.Corpo["services"].([]any)[0].(map[string]any)["application_name"] != nil {
		t.Errorf("corpo senza flag: %v", cc.Corpo)
	}
}

// updates manda l'elenco completo così com'è; un elenco vuoto non si invia senza --allow-empty.
func TestUpdates(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "aggiornamenti.json")
	_ = os.WriteFile(file, []byte(`[{"ref":"renovate/express-5.x","title":"Update express","url":"https://git.example/issues/1","state":"pending_approval","update_type":"major","impact":{"closes":{"critical":1,"high":2,"other":3},"adds":{"critical":0,"high":0,"other":1},"remains":{"critical":0,"high":0,"other":9},"target":"ghcr.io/x/y:2"},"packages":[{"name":"express","from":"4.0.0","to":"5.0.0"}]},{"ref":"renovate/vite-6.x","state":"open","packages":[]}]`), 0o600)
	p := nuova(t, nil, func(int, chiamata) (int, string) { return 202, `{"summary":"2 aggiornamenti in attesa"}` })
	if c := p.a.run([]string{"updates", "--file", file}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/dependency-updates")
	voci, _ := c.Corpo["updates"].([]any)
	if campo(t, c.Corpo, "engine") != "renovate" || len(voci) != 2 || voci[0].(map[string]any)["state"] != "pending_approval" ||
		campo(t, c.Corpo, "service", "name") == nil {
		t.Errorf("corpo: %s", c.Grezzo)
	}
	if im, _ := voci[0].(map[string]any)["impact"].(map[string]any); im == nil || im["target"] != "ghcr.io/x/y:2" || im["closes"].(map[string]any)["high"] != float64(2) {
		t.Errorf("l'impatto deve passare così com'è: %s", c.Grezzo)
	}
	if !strings.Contains(p.out.String(), "2 aggiornamenti in attesa") {
		t.Errorf("uscita: %s", p.out)
	}

	vuoto := filepath.Join(dir, "vuoto.json")
	_ = os.WriteFile(vuoto, []byte("[]"), 0o600)
	q := nuova(t, nil, nil)
	if c := q.a.run([]string{"updates", "--file", vuoto}); c != 2 || len(q.chiam) != 0 || !strings.Contains(q.err.String(), "--allow-empty") {
		t.Fatalf("elenco vuoto: uscita %d, invii %d: %s", c, len(q.chiam), q.tutto())
	}
	r := nuova(t, nil, nil)
	if c := r.a.run([]string{"updates", "--file", vuoto, "--allow-empty", "--engine", "dependabot"}); c != 0 {
		t.Fatalf("con --allow-empty: uscita %d: %s", c, r.tutto())
	}
	cc := r.uno(t)
	if l, ok := cc.Corpo["updates"].([]any); !ok || len(l) != 0 || campo(t, cc.Corpo, "engine") != "dependabot" {
		t.Errorf("corpo: %s", cc.Grezzo)
	}
}

func TestGateEsplicito(t *testing.T) {
	for body, want := range map[string]int{`{}`: 2, `{"result":"pass","mode":"warn"}`: 2, `{"result":"fail","mode":"block"}`: 1, `{"result":"pass","mode":"block"}`: 0} {
		p := nuova(t, map[string]string{"REGIA_APPLICATION": "APP", "REGIA_DIGEST": "sha256:" + strings.Repeat("a", 64)}, func(int, chiamata) (int, string) { return 200, body })
		if got := p.a.run([]string{"gate", "--environment", "prod", "--require-block"}); got != want {
			t.Errorf("%s: %d", body, got)
		}
		if campo(t, p.uno(t).Corpo, "digest") != "sha256:"+strings.Repeat("a", 64) {
			t.Fatal("impronta persa")
		}
	}
}
