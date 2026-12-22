package gitlab

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/gitlab/glapi"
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

// scopi che Regia usa: in sola lettura. Tutti gli altri sono in eccesso.
var (
	neededScopes  = []string{"read_api"}
	allowedScopes = []string{"read_api", "read_repository", "read_user", "read_registry", "read_virtual_registry"}
)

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
	res.Server = "GitLab " + ver.Version
	if it.Config.BaseURL == "https://gitlab.com/api/v4" {
		res.Server = "gitlab.com"
	}
	who, err := s.checkToken(ctx, cl, res)
	if err != nil {
		return fail(err)
	}
	reached, projects, err := reachTargets(ctx, cl, it.Config)
	if err != nil {
		return fail(err)
	}
	res.OK = true
	var what []string
	if len(reached) > 0 {
		what = append(what, pluralize(len(reached), "Gruppo raggiungibile", "Gruppi raggiungibili")+": "+strings.Join(reached, ", "))
	}
	if len(projects) > 0 {
		what = append(what, pluralize(len(projects), "Progetto raggiungibile", "Progetti raggiungibili")+": "+strings.Join(projects, ", "))
	}
	res.Message = fmt.Sprintf("Connessione riuscita con %s %s. %s.", res.Server, who, strings.Join(what, ". "))
	if r := cl.Rate(); r.Limit > 0 {
		res.RateLimit = &r
		res.Details = append(res.Details, fmt.Sprintf("Limite di velocità: %d richieste rimaste su %d.", r.Remaining, r.Limit))
	}
	return s.recordTest(ctx, a, id, res)
}

// checkToken ispeziona il token (scope, scadenza) e aggiunge a res avvisi e note; l'errore
// restituito chiude la prova come connessione non riuscita.
func (s *Service) checkToken(ctx context.Context, cl *glapi.Client, res *TestResult) (string, error) {
	who := "con un token"
	t, err := cl.TokenSelf(ctx)
	if err != nil {
		if e := (*glapi.Error)(nil); errors.As(err, &e) && (e.Status == 404 || e.Status == 403) {
			res.Warnings = append(res.Warnings, "Gli scope del token non si possono verificare (GitLab precedente alla 15.5, o un token che non si può ispezionare): controlla a mano che sia read_api.")
			return who, nil
		}
		return who, err
	}
	who = fmt.Sprintf("con il token «%s»", t.Name)
	res.Scopes = t.Scopes
	if t.Revoked || (t.Active != nil && !*t.Active) {
		return who, errors.New("il token è revocato o non più attivo")
	}
	if len(res.Scopes) == 0 {
		res.Scopes = []string{}
	}
	var missing, extra []string
	for _, n := range neededScopes {
		if !slices.Contains(t.Scopes, n) && !slices.Contains(t.Scopes, "api") {
			missing = append(missing, n)
		}
	}
	for _, sc := range t.Scopes {
		if !slices.Contains(allowedScopes, sc) {
			extra = append(extra, sc)
		}
	}
	if len(missing) > 0 {
		return who, fmt.Errorf("al token manca lo scope %s: senza non si leggono progetti, pipeline e Release. Crea un token di gruppo (ruolo Reporter) con lo scope read_api", strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		res.Warnings = append(res.Warnings, "Il token ha scope che Regia non usa: "+strings.Join(extra, ", ")+
			". Basta read_api: un token con scope di scrittura è un rischio inutile.")
	}
	return who, s.checkTokenExpiry(t, res)
}

// checkTokenExpiry segnala un token scaduto (errore), in scadenza (avviso) o senza scadenza (nota).
func (s *Service) checkTokenExpiry(t *glapi.TokenInfo, res *TestResult) error {
	if t.ExpiresAt == "" {
		res.Details = append(res.Details, "Il token non ha scadenza.")
		return nil
	}
	if exp, err := time.Parse("2006-01-02", t.ExpiresAt); err == nil {
		left := exp.Sub(s.o.Now())
		switch {
		case left < 0:
			return errors.New("il token è scaduto il " + exp.Format("02/01/2006"))
		case left < 14*24*time.Hour:
			res.Warnings = append(res.Warnings, fmt.Sprintf("Il token scade il %s: va rinnovato prima, altrimenti la sincronizzazione si ferma.", exp.Format("02/01/2006")))
		}
	}
	return nil
}

// reachTargets verifica che gruppi e progetti configurati si raggiungano e ne restituisce i percorsi.
func reachTargets(ctx context.Context, cl *glapi.Client, cfg Config) (reached, projects []string, err error) {
	for _, g := range cfg.Groups {
		gr, err := cl.Group(ctx, g)
		if err != nil {
			return nil, nil, fmt.Errorf("gruppo «%s»: %w", g, err)
		}
		reached = append(reached, gr.FullPath)
	}
	for _, p := range cfg.Projects {
		pr, err := cl.Project(ctx, p)
		if err != nil {
			return nil, nil, fmt.Errorf("progetto «%s»: %w", p, err)
		}
		projects = append(projects, pr.PathWithNamespace)
	}
	return reached, projects, nil
}

func pluralize(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (s *Service) recordTest(ctx context.Context, a Actor, id string, r *TestResult) (*TestResult, error) {
	err := s.o.DB.InTenant(context.WithoutCancel(ctx), a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.gitlab.test", "integration", id, struct {
			OK bool `json:"ok"`
		}{r.OK})
	})
	return r, err
}
