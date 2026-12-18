package main

import (
	"strings"
	"testing"
)

var prBranch = map[string]string{"GITHUB_REF_TYPE": "branch", "GITHUB_REF_NAME": "214/merge", "GITHUB_REF": "refs/pull/214/merge", "GITHUB_HEAD_REF": "feature/ritiro-serale", "GITHUB_BASE_REF": "develop"}

func firstBranch(t *testing.T, c call) map[string]any {
	t.Helper()
	l, ok := c.Corpo["items"].([]any)
	if !ok || len(l) != 1 {
		t.Fatalf("items: %s", c.Grezzo)
	}
	return l[0].(map[string]any)
}

// La pull request si ricava dalla CI e dal file dell'evento, senza opzioni.
func TestBranchFromPullRequest(t *testing.T) {
	env := map[string]string{"GITHUB_EVENT_PATH": scrivi(t, "evento.json", `{"pull_request":{"title":"Ritiro serale","html_url":"https://example/pull/214","state":"open","draft":true,"created_at":"2026-12-01T08:00:00Z","head":{"sha":"abc123"}}}`)}
	for k, v := range prBranch {
		env[k] = v
	}
	p := nuova(t, env, nil)
	if c := p.a.run([]string{"branch"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/branches")
	r := firstBranch(t, c)
	for k, v := range map[string]any{"ref": "feature/ritiro-serale", "kind": "pull_request", "number": float64(214), "title": "Ritiro serale", "target": "develop", "state": "draft", "origin": "person", "commit": "abc123", "url": "https://example/pull/214"} {
		if r[k] != v {
			t.Errorf("%s = %v, atteso %v", k, r[k], v)
		}
	}
}

func TestRamo(t *testing.T) {
	p := nuova(t, map[string]string{"GITHUB_REF_TYPE": "branch", "GITHUB_REF_NAME": "renovate/vite-8"}, nil)
	if c := p.a.run([]string{"branch", "--target", "develop"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	r := firstBranch(t, p.uno(t))
	if r["kind"] != "branch" || r["origin"] != "bot" || r["target"] != "develop" || r["number"] != nil {
		t.Errorf("ramo: %v", r)
	}
	// Un altro ramo non prende il commit di quello in cui gira la pipeline.
	p = nuova(t, map[string]string{"GITHUB_REF_TYPE": "branch", "GITHUB_REF_NAME": "main"}, nil)
	if c := p.a.run([]string{"branch", "--ref", "vecchio", "--state", "deleted"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	if r := firstBranch(t, p.uno(t)); r["state"] != "deleted" || r["commit"] != nil {
		t.Errorf("ramo: %v", r)
	}
	// Su un tag il ramo non c'è.
	for _, args := range [][]string{{"branch"}, {"branch", "--ref", "x", "--state", "boh"}, {"branch", "--complete"}} {
		p := nuova(t, nil, nil)
		if c := p.a.run(args); c != 2 || len(p.chiam) != 0 {
			t.Errorf("%v: uscita %d, chiamate %d", args, c, len(p.chiam))
		}
	}
	p = nuova(t, nil, nil)
	if c := p.a.run([]string{"branch", "--file", scrivi(t, "rami.json", `[{"ref":"main","default":true}]`), "--complete"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	if c := p.uno(t); c.Corpo["complete"] != true || firstBranch(t, c)["ref"] != "main" {
		t.Errorf("corpo: %s", c.Grezzo)
	}
}

// I rilievi partono senza i pezzi di codice: per un segreto sarebbero il segreto.
func TestRilievi(t *testing.T) {
	f := scrivi(t, "r.sarif", `{"version":"2.1.0","runs":[{"results":[{"ruleId":"chiave","locations":[{"physicalLocation":{"region":{"startLine":4,"snippet":{"text":"VALORE-SEGRETO"}},"contextRegion":{"snippet":{"text":"VALORE-SEGRETO"}}}}]}]}]}`)
	p := nuova(t, map[string]string{"GITHUB_REF_TYPE": "branch", "GITHUB_REF_NAME": "main"}, nil)
	if c := p.a.run([]string{"findings", "--category", "secret", "--file", f}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t)
	controlla(t, c, "/api/v1/devsecops/findings")
	if c.Corpo["category"] != "secret" || c.Corpo["branch"] != "main" || c.Corpo["version"] != nil || strings.Contains(string(c.Grezzo), "VALORE-SEGRETO") || !strings.Contains(string(c.Grezzo), `"startLine":4`) {
		t.Errorf("corpo: %s", c.Grezzo)
	}
	p = nuova(t, nil, nil) // su un tag: della versione
	if c := p.a.run([]string{"findings", "--category", "code", "--file", f}); c != 0 || p.uno(t).Corpo["version"] != "1.4.0" {
		t.Errorf("uscita %d: %s", c, p.tutto())
	}
	for _, args := range [][]string{{"findings", "--category", "boh", "--file", f}, {"findings", "--category", "code", "--file", scrivi(t, "x.json", `{}`)}} {
		p := nuova(t, nil, nil)
		if c := p.a.run(args); c != 2 || len(p.chiam) != 0 {
			t.Errorf("%v: uscita %d", args, c)
		}
	}
}

// Una versione non ancora uscita, con il numero del change provvisorio: l'ambiente non serve.
func TestCandidateVersion(t *testing.T) {
	p := nuova(t, nil, nil)
	if c := p.a.run([]string{"release", "--state", "candidate", "--change", "TMP-318", "--provisional", "--change-title", "Tariffe di Natale", "--planned-for", "2026-12-10"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t).Corpo
	if c["state"] != "candidate" || c["change_provisional"] != true || c["change_title"] != "Tariffe di Natale" || c["planned_for"] != "2026-12-10T00:00:00Z" || c["environment"] != nil {
		t.Errorf("corpo: %v", c)
	}
	p = nuova(t, nil, nil)
	if c := p.a.run([]string{"release", "--state", "approved", "--change", "CHG-2240", "--change-alias", "TMP-318"}); c != 0 || campo(t, p.uno(t).Corpo, "change_aliases").([]any)[0] != "TMP-318" {
		t.Errorf("uscita %d: %s", c, p.tutto())
	}
	for _, args := range [][]string{{"release"}, {"release", "--state", "boh"}, {"release", "--state", "candidate", "--provisional"}, {"release", "--state", "candidate", "--planned-for", "domani"}} {
		p := nuova(t, nil, nil)
		if c := p.a.run(args); c != 2 || len(p.chiam) != 0 {
			t.Errorf("%v: uscita %d", args, c)
		}
	}
}

// Approvata ma non installata, e l'ambiente temporaneo di un ramo.
func TestInstallationPendingAndTemporary(t *testing.T) {
	p := nuova(t, nil, nil)
	if c := p.a.run([]string{"deploy", "--environment", "produzione", "--status", "waiting", "--note", "Finestra di giovedì"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	if c := p.uno(t).Corpo; c["status"] != "waiting" || c["note"] != "Finestra di giovedì" || c["temporary"] != nil || c["branch"] != nil {
		t.Errorf("corpo: %v", c)
	}
	p = nuova(t, prBranch, nil)
	if c := p.a.run([]string{"deploy", "--environment", "ritiro-serale", "--temporary", "--expires-at", "2026-12-20", "--health", "healthy"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	if c := p.uno(t).Corpo; c["temporary"] != true || c["branch"] != "feature/ritiro-serale" || c["expires_at"] != "2026-12-20T00:00:00Z" || c["health"] != "healthy" {
		t.Errorf("corpo: %v", c)
	}
	for _, args := range [][]string{{"--health", "boh"}, {"--expires-at", "2026-12-20"}, {"--status", "boh"}} {
		p := nuova(t, nil, nil)
		if c := p.a.run(append([]string{"deploy", "--environment", "x"}, args...)); c != 2 || len(p.chiam) != 0 {
			t.Errorf("%v: uscita %d", args, c)
		}
	}
}

// Un controllo in corso, con la fase e la pull request.
func TestControlInProgress(t *testing.T) {
	p := nuova(t, prBranch, nil)
	if c := p.a.run([]string{"check", "--name", "test", "--stage", "Prove", "--outcome", "running"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	c := p.uno(t).Corpo
	k := c["checks"].([]any)[0].(map[string]any)
	if c["status"] != "running" || c["target"] != "develop" || c["pull_request"] != float64(214) || k["stage"] != "Prove" || k["outcome"] != "running" {
		t.Errorf("corpo: %v", c)
	}
}
