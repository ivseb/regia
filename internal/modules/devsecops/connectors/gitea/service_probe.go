package gitea

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/platform/db"
)

// TestResult è l'esito della prova di connessione.
type TestResult struct {
	OK        bool             `json:"ok"`
	Message   string           `json:"message"`
	Details   []string         `json:"details"`
	Warnings  []string         `json:"warnings"`
	Server    string           `json:"server"`
	Scopes    []string         `json:"scopes"`
	RateLimit *ghapi.RateLimit `json:"rate_limit,omitempty"`
}

// Test prova la connessione con la configurazione salvata.
func (s *Service) Test(ctx context.Context, a Actor, id string) (*TestResult, error) {
	var it *Integration
	var sec secrets
	if err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, sec, err = s.load(ctx, tx, id)
		return err
	}); err != nil {
		return nil, err
	}
	res := &TestResult{Details: []string{}, Warnings: []string{}, Scopes: []string{}}
	fail := func(err error) (*TestResult, error) {
		res.OK = false
		res.Message = "Connessione non riuscita: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cl, err := s.client(it.Config, sec)
	if err != nil {
		return fail(err)
	}
	ver, err := cl.Version(ctx)
	if err != nil {
		return fail(err)
	}
	res.Server = "Gitea " + ver.Version
	me, err := cl.Self(ctx)
	if err != nil {
		return fail(err) // 401: token scaduto, revocato o sbagliato
	}
	who := fmt.Sprintf("come «%s»", me.Login)
	// Gitea non mostra gli scope di un token: si ricorda quali servono.
	res.Details = append(res.Details, "Gitea non permette di leggere i permessi del token: servono solo «repository: lettura» e «organization: lettura». Un token con permessi di scrittura è un rischio inutile.")
	var reached []string
	for _, o := range it.Config.Owners {
		if _, err := cl.Owner(ctx, o); err != nil {
			return fail(fmt.Errorf("proprietario «%s»: %w", o, err))
		}
		reached = append(reached, o)
	}
	var repos []string
	for _, p := range it.Config.Repositories {
		pr, err := cl.Repo(ctx, p)
		if err != nil {
			return fail(fmt.Errorf("repository «%s»: %w", p, err))
		}
		repos = append(repos, pr.FullName)
	}
	res.OK = true
	var what []string
	if len(reached) > 0 {
		what = append(what, pluralize(len(reached), "Proprietario raggiungibile", "Proprietari raggiungibili")+": "+strings.Join(reached, ", "))
	}
	if len(repos) > 0 {
		what = append(what, pluralize(len(repos), "Repository raggiungibile", "Repository raggiungibili")+": "+strings.Join(repos, ", "))
	}
	res.Message = fmt.Sprintf("Connessione riuscita con %s %s. %s.", res.Server, who, strings.Join(what, ". "))
	return s.recordTest(ctx, a, id, res)
}

func pluralize(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (s *Service) recordTest(ctx context.Context, a Actor, id string, r *TestResult) (*TestResult, error) {
	err := s.o.DB.InTenant(context.WithoutCancel(ctx), a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.gitea.test", "integration", id, testAudit{OK: r.OK})
	})
	return r, err
}
