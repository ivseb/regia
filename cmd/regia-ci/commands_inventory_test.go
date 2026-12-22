package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inventory manda l'elenco completo dei servizi; un elenco vuoto non si invia.
func TestInventory(t *testing.T) {
	p := nuova(t, nil, func(n int, c call) (int, string) {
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
func TestInventoryApplications(t *testing.T) {
	p := nuova(t, nil, func(n int, c call) (int, string) {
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
	r := nuova(t, nil, func(n int, c call) (int, string) { return 200, `{"declared":2}` })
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
	p := nuova(t, nil, func(int, call) (int, string) { return 202, `{"summary":"2 aggiornamenti in attesa"}` })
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
		p := nuova(t, map[string]string{"REGIA_APPLICATION": "APP", "REGIA_DIGEST": "sha256:" + strings.Repeat("a", 64)}, func(int, call) (int, string) { return 200, body })
		if got := p.a.run([]string{"gate", "--environment", "prod", "--require-block"}); got != want {
			t.Errorf("%s: %d", body, got)
		}
		if campo(t, p.uno(t).Corpo, "digest") != "sha256:"+strings.Repeat("a", 64) {
			t.Fatal("impronta persa")
		}
	}
}
