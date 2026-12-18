//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
	"time"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/requirements"
)

// La sincronizzazione del connettore GitHub rilegge il file di Renovate quando cambia il ramo
// principale e chiude le proposte di Regia che non sono più aperte: unita la pull request, la
// scheda del servizio dice «usa la configurazione di Regia» senza «Rileggi». I deployment di
// GitHub Pages (il sito del repository) non diventano un ambiente.
func TestGitHubRenovateRilettoDallaSincronizzazione(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	e := newGHEnv(t)
	eng := engine.New()
	dso := devsecops.Register(eng, requirements.Register(eng, approval.Register(eng)))
	e.gh = ghconn.New(ghconn.Options{DB: d, Ingestor: dso, AllowPrivate: true, Timeout: 5 * time.Second,
		Sleep: func(context.Context, time.Duration) error { return nil }})
	a := ghconn.Actor{TenantID: e.ten.TenantID, AccountID: e.ten.AdminAccountID, MemberID: e.ten.AdminMemberID}
	for _, app := range []map[string]any{{"name": "Ordini", "code": "ORD"}, {"name": "Pagamenti", "code": "PAG"}} {
		e.admin.do("POST", "/api/v1/architecture/applications", app, http.StatusCreated)
	}
	pid, err := e.gh.CreateProfile(ctx, a, ghconn.ProfileInput{Preset: profile.PresetGitOpsArgo})
	if err != nil {
		t.Fatal(err)
	}
	in := e.integrationInput(pid)
	id, err := e.gh.Create(ctx, a, ghconn.Input{Name: "GHES", BaseURL: in["base_url"].(string), Owners: []string{"esempio"}, AuthMode: "app",
		AppID: e.fg.AppID, InstallationID: e.fg.InstallationID, PrivateKey: e.fg.PrivateKeyPEM(), ProfileID: pid, PrivateNetwork: true, CACertificate: e.caPEM})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.gh.Discover(ctx, a, id); err != nil {
		t.Fatal(err)
	}
	repos, _ := e.gh.Repositories(ctx, e.ten.TenantID, id)
	var ids []string
	for _, r := range repos {
		if r.Status == "suggested" {
			ids = append(ids, r.ID)
		}
	}
	if _, err := e.gh.AcceptSuggestions(ctx, a, id, ids); err != nil {
		t.Fatal(err)
	}
	const repo = "esempio/pagamenti-api"
	sha := e.fg.SetFile(repo, "main", "README.md", []byte("# pagamenti\n"))
	e.fg.AddDeployment(repo, "github-pages", "main", sha, nil, "failure", time.Now().Add(-time.Hour))
	sync := func(step string) {
		t.Helper()
		if _, err := e.gh.SyncNow(ctx, a, id, false); err != nil {
			t.Fatal(err)
		}
		e.gh.WaitIdle()
		runs, _ := e.gh.Runs(ctx, e.ten.TenantID, id)
		if runs[0].Status != "ok" && runs[0].Status != "partial" || len(runs[0].Stats.Errors) > 0 {
			t.Fatalf("%s: %+v", step, runs[0])
		}
	}
	one := func(q string) (n int) {
		t.Helper()
		if err := d.Owner.QueryRow(ctx, q, e.ten.TenantID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	view := func() map[string]any {
		return e.admin.do("GET", "/api/v1/devsecops/renovate/services/pagamenti-api", nil, http.StatusOK)
	}

	// 1. Prima sincronizzazione: il repository è letto, senza file di Renovate; GitHub Pages no.
	sync("prima")
	if v := view(); obj0(v["comparison"])["status"] != "missing" || v["missing_read_at"] == nil {
		t.Fatalf("letto senza file: %s", jsonString(v))
	}
	if n := one("select count(*) from environments where tenant_id = $1 and lower(name) = 'github-pages'"); n != 0 {
		t.Fatal("GitHub Pages registrato come ambiente")
	}
	if n := one("select count(*) from deployments where tenant_id = $1"); n == 0 {
		t.Fatal("i deployment degli ambienti veri non sono stati letti")
	}

	// 2. Regia propone la configurazione (la pull request è aperta): la proposta resta aperta.
	content := []byte(view()["content"].(string))
	pr := e.fg.AddPull(repo, "regia-azioni-esempio[bot]", "Renovate: configurazione dalla politica di Regia", "regia/renovate-1", "")
	if _, err := d.Owner.Exec(ctx, `insert into renovate_proposals (tenant_id, service_id, repository, path, branch, pr_number, created_at)
		select tenant_id, id, $2, 'renovate.json', 'regia/renovate-1', $3, now() - interval '1 minute' from services where tenant_id = $1 and name = 'pagamenti-api'`,
		e.ten.TenantID, repo, pr); err != nil {
		t.Fatal(err)
	}
	sync("con la proposta aperta")
	if p := obj0(listOf(view()["proposals"])[0]); p["closed_at"] != nil {
		t.Fatalf("proposta chiusa mentre è aperta: %s", jsonString(p))
	}

	// 3. La pull request si unisce: il file arriva sul ramo principale, la proposta si chiude e
	// la configurazione risulta allineata senza «Rileggi».
	e.fg.ClosePull(repo, pr)
	e.fg.SetFile(repo, "main", "renovate.json", content)
	sync("dopo l'unione")
	v := view()
	if obj0(v["comparison"])["status"] != "aligned" || obj0(v["current"])["source"] != "connector" {
		t.Fatalf("configurazione dopo l'unione: %s", jsonString(v))
	}
	if p := obj0(listOf(v["proposals"])[0]); p["closed_at"] == nil {
		t.Fatalf("proposta ancora aperta: %s", jsonString(p))
	}
	// Il ramo non cambia: il file non si rilegge (una richiesta in meno a ogni giro).
	e.fg.Requests(true)
	sync("senza cambi")
	if n := e.fg.Count("/contents/renovate.json"); n != 0 {
		t.Fatalf("file riletto senza cambi del ramo: %d letture", n)
	}
}
