package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeTools finge i tre strumenti: scrive i risultati dove li scriverebbero, con i percorsi come li danno davvero.
func fakeTools(t *testing.T, p *prova, dir string, launched *[]string) {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	after := func(args []string, name string) string { return args[slices.Index(args, name)+1] }
	p.a.esegui = func(tool string, args ...string) error {
		*launched = append(*launched, tool+" "+strings.Join(args, " "))
		file, body := "", ""
		switch tool {
		case "2ms":
			file = after(args, "--report-path")
			body = `{"runs":[{"tool":{"driver":{"name":"2ms"}},"results":[{"ruleId":"r1","message":{"text":"Trovato"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"` + real + `/src/a.ts"},"region":{"startLine":3,"snippet":{"text":"valore-segreto"}}}}]}]}]}`
		case "kics":
			file = filepath.Join(after(args, "-o"), "config.json")
			wd, _ := os.Getwd()
			rel, _ := filepath.Rel(wd, filepath.Join(real, "Dockerfile"))
			body = `{"kics_version":"v2","queries":[{"query_name":"Missing User","files":[{"file_name":"` + rel + `","line":1,"search_value":"valore-segreto"}]}]}`
		case "opengrep":
			file = after(args, "--output")
			body = `{"runs":[{"results":[]}]}`
		}
		return os.WriteFile(file, []byte(body), 0o600)
	}
}

func project(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM alpine:3.24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAnalyzeSendsRelativePathsAndNoSecret(t *testing.T) {
	p := nuova(t, nil, nil)
	dir := project(t)
	var launched []string
	fakeTools(t, p, dir, &launched)
	if c := p.a.run([]string{"analyze", "--dir", dir}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	// Senza regole l'analisi del codice si salta, e lo si dice.
	if len(launched) != 2 || len(p.chiam) != 2 || !strings.Contains(p.err.String(), "--rules") {
		t.Fatalf("lanciati %q, invii %d: %s", launched, len(p.chiam), p.tutto())
	}
	if !strings.Contains(launched[0], "--disable-console-report") || strings.Contains(launched[0], "--validate") {
		t.Errorf("2ms scriverebbe i segreti nel registro, o contatterebbe i fornitori: %s", launched[0])
	}
	for i, want := range []struct{ category, scanner, path string }{{"secret", "2ms", `"uri":"src/a.ts"`}, {"config", "kics", `"file_name":"Dockerfile"`}} {
		c := p.chiam[i]
		if c.Percorso != "/api/v1/devsecops/findings" || campo(t, c.Corpo, "category") != want.category || campo(t, c.Corpo, "scanner") != want.scanner {
			t.Errorf("invio %d: %s", i, c.Grezzo)
		}
		if !strings.Contains(string(c.Grezzo), want.path) || strings.Contains(string(c.Grezzo), "valore-segreto") {
			t.Errorf("percorso o segreto sbagliato: %s", c.Grezzo)
		}
	}
}

func TestAnalyzeKeepsGoingAndSaysWhatIsMissing(t *testing.T) {
	p := nuova(t, nil, nil)
	dir := project(t)
	var launched []string
	fakeTools(t, p, dir, &launched)
	good := p.a.esegui
	p.a.esegui = func(tool string, args ...string) error {
		if tool == "2ms" {
			return errors.New("exit status 1")
		}
		return good(tool, args...)
	}
	if c := p.a.run([]string{"analyze", "--dir", dir, "--rules", "regole.yml", "--validate-secrets"}); c != 2 {
		t.Errorf("un'analisi fallita deve farsi notare: uscita %d", c)
	}
	if len(p.chiam) != 2 || campo(t, p.chiam[1].Corpo, "category") != "code" {
		t.Errorf("le altre analisi dovevano arrivare: %d invii", len(p.chiam))
	}
}

func TestAnalyzeRefusesWhatWouldCloseEverything(t *testing.T) {
	p := nuova(t, nil, nil)
	if c := p.a.run([]string{"analyze", "--dir", t.TempDir()}); c != 2 || len(p.chiam) != 0 || !strings.Contains(p.tutto(), "è vuota") {
		t.Errorf("cartella vuota: uscita %d, invii %d: %s", c, len(p.chiam), p.tutto())
	}
	dir := project(t)
	p.a.cerca = func(string) (string, error) { return "", errors.New("assente") }
	for _, args := range [][]string{{"--only", "secrets"}, {"--only", "code"}, {"--only", "altro"}, {}} {
		p.err.Reset()
		if c := p.a.run(append([]string{"analyze", "--dir", dir}, args...)); c != 2 || len(p.chiam) != 0 || p.err.Len() == 0 {
			t.Errorf("%v: uscita %d, invii %d: %s", args, c, len(p.chiam), p.err)
		}
	}
}

func TestBaseImage(t *testing.T) {
	for name, x := range map[string]struct{ file, want string }{
		"un passo":            {"FROM node:24-alpine\nRUN x\n", "node:24-alpine"},
		"solo l'ultimo passo": {"FROM golang:1.26 AS build\nFROM --platform=$TARGETPLATFORM alpine:3.24\nCOPY --from=build /a /a\n", "alpine:3.24"},
		"passi con un nome":   {"FROM node:24 AS base\nFROM base AS build\nFROM base\n", "node:24"},
		"ARG globale":         {"ARG NODE=\"24-alpine\"\nFROM node:${NODE}\nARG NODE=18\n", "node:24-alpine"},
		"valore di riserva":   {"FROM node:${NODE:-24}\n", "node:24"},
		"ARG senza valore":    {"ARG NODE\nFROM node:${NODE}\n", ""},
		"da zero":             {"FROM golang:1.26 AS build\nFROM scratch\n", ""},
		"senza FROM":          {"RUN x\n", ""},
	} {
		if got := baseImage(x.file); got != x.want {
			t.Errorf("%s: %q, atteso %q", name, got, x.want)
		}
	}
}

func TestScanTellsBaseImages(t *testing.T) {
	p := nuova(t, nil, nil)
	file := filepath.Join(project(t), "Dockerfile")
	var bases []string
	p.a.esegui = func(tool string, args ...string) error {
		for i, s := range args {
			if f, ok := strings.CutPrefix(s, "cyclonedx-json="); ok {
				_ = os.WriteFile(f, []byte(`{"components":[{"name":"x"}]}`), 0o600)
			}
			if s == "--file" {
				_ = os.WriteFile(args[i+1], []byte(`{"matches":[]}`), 0o600)
			}
		}
		if strings.HasPrefix(args[0], "registry:") {
			bases = append(bases, args[0])
		}
		return nil
	}
	if c := p.a.run([]string{"scan", "--image", "app:1", "--dockerfile", file}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	sent := p.chiam[1].Corpo
	list, _ := campo(t, sent, "base_images").([]any)
	if len(bases) != 1 || bases[0] != "registry:alpine:3.24" || len(list) != 1 || campo(t, sent, "includes_image") != true {
		t.Errorf("immagini %q, inviato %v", bases, sent)
	}
}
