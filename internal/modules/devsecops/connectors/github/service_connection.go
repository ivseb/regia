package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

func (s *Service) httpClient(p ghapi.Policy, ca string) (*http.Client, error) {
	h := sha256.Sum256([]byte(ca))
	key := p.String() + "|" + hex.EncodeToString(h[:8])
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.clients[key]; ok {
		return c, nil
	}
	c, err := ghapi.NewHTTPClient(p, ca, s.o.Timeout)
	if err != nil {
		return nil, err
	}
	telemetry.Instrument(c, "github")
	s.clients[key] = c
	return c, nil
}

func (s *Service) client(id string, c Config, sec secrets) (*ghapi.Client, error) {
	hc, err := s.httpClient(s.policy(c), c.CACertificate)
	if err != nil {
		return nil, err
	}
	return ghapi.New(ghapi.Options{
		BaseURL: c.BaseURL, HTTP: hc, Tokens: s.tokens, CacheKey: id, MaxWait: s.o.MaxWait, Sleep: s.o.Sleep, Now: s.o.Now,
		Auth: ghapi.Auth{Mode: c.AuthMode, Token: sec.Token, AppID: c.AppID, InstallationID: c.InstallationID, PrivateKeyPEM: sec.PrivateKey},
	})
}

// TestResult è l'esito della prova di connessione.
type TestResult struct {
	OK        bool             `json:"ok"`
	Message   string           `json:"message"`
	Details   []string         `json:"details"`
	Warnings  []string         `json:"warnings"`
	Server    string           `json:"server"`
	RateLimit *ghapi.RateLimit `json:"rate_limit,omitempty"`
}

// requiredPermissions sono i permessi minimi (in sola lettura) della GitHub App.
var requiredPermissions = []string{"contents", "metadata", "deployments", "checks"}

// testApp prova la GitHub App: identità, installazione, permessi (mancanti o di scrittura) e token.
// Restituisce come ci si presenta nel messaggio di esito.
func testApp(ctx context.Context, cl *ghapi.Client, it *Integration, res *TestResult) (string, error) {
	app, err := cl.App(ctx)
	if err != nil {
		return "", err
	}
	who := fmt.Sprintf("come GitHub App «%s»", app.Name)
	inst, err := cl.Installation(ctx)
	if err != nil {
		return "", fmt.Errorf("installazione %s non trovata: %w", it.Config.InstallationID, err)
	}
	res.Details = append(res.Details, fmt.Sprintf("Installazione %d su %s (%s).", inst.ID, inst.Account.Login, selection(inst.RepositorySelection)))
	var missing []string
	for _, p := range requiredPermissions {
		if inst.Permissions[p] == "" {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		res.Warnings = append(res.Warnings, "Permessi mancanti nella App: "+strings.Join(missing, ", ")+" (in sola lettura).")
	}
	if ghapi.HasWrite(inst.Permissions) {
		res.Details = append(res.Details, "Adozione guidata: la App può aprire pull request («Contents» e «Pull requests» in scrittura).")
	} else {
		res.Details = append(res.Details, "Adozione guidata: senza i permessi facoltativi «Contents» e «Pull requests» in scrittura i file si scaricano invece di aprire una pull request.")
	}
	var write []string
	for p, v := range inst.Permissions {
		// «contents» e «pull_requests» in scrittura sono facoltativi: servono all'adozione guidata.
		if (v == "write" || v == "admin") && !slices.Contains(ghapi.WritePermissions, p) {
			write = append(write, p)
		}
	}
	slices.Sort(write)
	if len(write) > 0 {
		res.Warnings = append(res.Warnings, "La App ha permessi di scrittura che Regia non usa: "+strings.Join(write, ", ")+".")
	}
	if err := cl.CheckToken(ctx); err != nil {
		return "", err
	}
	return who, nil
}

// testProbeChecks prova a leggere i check run di un repository associato: se il token non può, avvisa da dove si leggeranno.
func testProbeChecks(ctx context.Context, cl *ghapi.Client, probeRepo, probeBranch string, res *TestResult) {
	if probeRepo == "" || probeBranch == "" {
		return
	}
	if sha, err := cl.BranchHead(ctx, probeRepo, probeBranch); err == nil {
		if _, err := cl.CheckRuns(ctx, probeRepo, sha); ghapi.IsForbidden(err) {
			if _, via, ferr := cl.ChecksWithFallback(ctx, probeRepo, sha); ferr == nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("Check run non leggibili su %s (403): i controlli si leggeranno da %s.", probeRepo,
					map[string]string{"actions": "GitHub Actions", "statuses": "stati del commit"}[via]))
			} else {
				res.Warnings = append(res.Warnings, fmt.Sprintf("Controlli non leggibili su %s (403): concedi al token «Actions» o «Commit statuses» in lettura.", probeRepo))
			}
		}
	}
}

// Test prova la connessione con la configurazione salvata.
func (s *Service) Test(ctx context.Context, a Actor, id string) (*TestResult, error) {
	var it *Integration
	var sec secrets
	// Un repository associato e privato, se c'è: serve a provare la lettura dei check run.
	var probeRepo, probeBranch string
	if err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if it, sec, err = s.load(ctx, tx, id); err != nil {
			return err
		}
		probe, err := githubsql.New(tx).ProbeRepository(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
		probeRepo, probeBranch = probe.FullName, probe.DefaultBranch
		return err
	}); err != nil {
		return nil, err
	}
	res := &TestResult{Details: []string{}, Warnings: []string{}}
	fail := func(err error) *TestResult {
		res.OK = false
		res.Message = "Connessione non riuscita: " + err.Error()
		return res
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cl, err := s.client(id, it.Config, sec)
	if err != nil {
		return s.recordTest(ctx, a, id, fail(err))
	}
	who := "con un token"
	if it.Config.AuthMode == "app" {
		if who, err = testApp(ctx, cl, it, res); err != nil {
			return s.recordTest(ctx, a, id, fail(err))
		}
	}
	rate, err := cl.RateLimitNow(ctx)
	if err != nil {
		return s.recordTest(ctx, a, id, fail(err))
	}
	res.RateLimit = &rate
	if sc := cl.Scopes(); sc != "" {
		res.Details = append(res.Details, "Scope del token: "+sc+".")
	}
	var reached []string
	for _, o := range it.Config.Owners {
		acc, err := cl.Owner(ctx, o)
		if err != nil {
			return s.recordTest(ctx, a, id, fail(fmt.Errorf("organizzazione «%s»: %w", o, err)))
		}
		reached = append(reached, acc.Login)
	}
	res.Server = "github.com"
	if v := cl.ServerVersion(); v != "" {
		res.Server = "GitHub Enterprise Server " + v
	} else if it.Config.BaseURL != "https://api.github.com" {
		res.Server = "GitHub Enterprise Server"
	}
	if it.Config.AuthMode != "app" && strings.HasPrefix(sec.Token, "github_pat_") {
		res.Details = append(res.Details, "Token fine-grained: GitHub non offre il permesso «Checks»; i controlli si leggono dalle Actions (permesso «Actions» in lettura) o dagli stati dei commit («Commit statuses»).")
	}
	testProbeChecks(ctx, cl, probeRepo, probeBranch, res)
	res.OK = true
	what := "Organizzazione raggiungibile"
	if len(reached) > 1 {
		what = "Organizzazioni raggiungibili"
	}
	res.Message = fmt.Sprintf("Connessione riuscita con %s %s. %s: %s.", res.Server, who, what, strings.Join(reached, ", "))
	res.Details = append(res.Details, fmt.Sprintf("Limite di velocità: %d richieste rimaste su %d.", rate.Remaining, rate.Limit))
	return s.recordTest(ctx, a, id, res)
}

func selection(s string) string {
	if s == "all" {
		return "tutti i repository"
	}
	return "repository scelti"
}

func (s *Service) recordTest(ctx context.Context, a Actor, id string, r *TestResult) (*TestResult, error) {
	s.mu.Lock()
	delete(s.caps, id) // la prova di connessione rilegge anche i permessi di scrittura (adopt.go)
	s.mu.Unlock()
	err := s.o.DB.InTenant(context.WithoutCancel(ctx), a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.github.test", "integration", id, connectionTestAudit{OK: r.OK})
	})
	return r, err
}
