// Package gitea è il connettore Gitea (e Forgejo, istanze self-hosted comprese) di DevSecOps
// (pilota: i repository pubblici su GitHub e quelli di un Gitea
// locale). Legge da Gitea, con un profilo di pipeline, ciò che le pipeline producono e lo
// consegna al modulo devsecops come oggetti del contratto neutro (contract.Ingestor), lo
// stesso dei connettori GitHub e GitLab. Non scrive mai su Gitea.
//
//   - Integrazione (tabella integrations, kind gitea): indirizzo base dell'istanza (anche
//     http su una rete interna), fino a 20 proprietari (organizzazioni o utenti) oppure
//     repository singoli, token di accesso in sola lettura, intervallo, profilo, rete
//     interna. Il token è cifrato con la chiave applicativa e non torna mai (service.go).
//   - Scoperta dei repository dei proprietari e proposta di associazione alle applicazioni
//     del catalogo, confermata da una persona (repos.go).
//   - Sincronizzazione incrementale: release con i loro allegati e stati dei commit del
//     branch predefinito come check run (sync.go). Gitea non ha «deployment».
//   - Webhook in ingresso firmati (X-Gitea-Signature, HMAC-SHA256) con consegne
//     deduplicate (webhook.go).
//   - Anteprima del profilo su un repository (preview.go) e preset (preset.go).
//
// Condivide con il connettore GitHub le tabelle generiche dei connettori (connector_*),
// i profili di pipeline, la politica SSRF e la CA interna (ghapi.Policy, ghapi.NewHTTPClient).
package gitea

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/gitea/giteaapi"
	"regia/internal/modules/devsecops/connectors/gitea/internal/giteasql"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
)

// Kind è il tipo dell'integrazione nella tabella integrations.
const Kind = "gitea"

// Error è un errore da mostrare così com'è (stessa forma di quello del connettore GitHub).
type Error = ghconn.Error

// Actor è chi configura o avvia (amministratore del tenant).
type Actor = ghconn.Actor

func invalid(field, msg string) error {
	return &Error{Status: 422, Code: "validation", Field: field, Msg: msg}
}

var (
	// ErrNotFound: l'integrazione Gitea non esiste nell'organizzazione (404).
	ErrNotFound = &Error{Status: 404, Code: "integration.not_found", Msg: "integrazione inesistente"}
	// ErrRepoNotFound: il repository non è tra quelli letti dall'integrazione (404).
	ErrRepoNotFound = &Error{Status: 404, Code: "repository.not_found", Msg: "repository inesistente"}
	// ErrBusy: per questa integrazione c'è già una sincronizzazione in corso (409): non se ne avvia una seconda.
	ErrBusy = &Error{Status: 409, Code: "sync.running", Msg: "una sincronizzazione di questa integrazione è già in corso"}
)

// Options configura il servizio.
type Options struct {
	DB  *db.DB
	Box *secretbox.Box
	// Ingestor salva gli oggetti del contratto (modulo devsecops); nil = nessuna archiviazione.
	Ingestor contract.Ingestor
	// Dev toglie la protezione SSRF (http e indirizzi locali: il finto Gitea di sviluppo).
	Dev bool
	// AllowPrivate è il consenso dell'operatore alle reti interne (REGIA_CONNECTOR_ALLOW_PRIVATE).
	AllowPrivate bool
	Log          *slog.Logger
	// Timeout di una risposta di Gitea (default 30 s).
	Timeout time.Duration
	// MaxWait è l'attesa massima per un limite di velocità (default 60 s).
	MaxWait time.Duration
	// Sleep e Now si sostituiscono nei test.
	Sleep func(context.Context, time.Duration) error
	Now   func() time.Time
}

// Service gestisce le integrazioni Gitea di tutti i tenant.
type Service struct {
	o       Options
	mu      sync.Mutex
	clients map[string]*http.Client
	wg      sync.WaitGroup
}

// New crea il servizio. Senza indicazioni usa una chiave dei segreti casuale (valida solo per il processo), il log predefinito, 30 s di attesa per risposta e nessuna archiviazione degli oggetti letti.
func New(o Options) *Service {
	if o.Box == nil {
		o.Box = secretbox.Random()
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Ingestor == nil {
		o.Ingestor = ghconn.DiscardIngestor{}
	}
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Service{o: o, clients: map[string]*http.Client{}}
}

// AllowPrivate dice se l'operatore consente le reti interne.
func (s *Service) AllowPrivate() bool { return s.o.AllowPrivate || s.o.Dev }

// Dev dice se la protezione SSRF è spenta (modalità sviluppo).
func (s *Service) Dev() bool { return s.o.Dev }

// Storing dice se c'è un'archiviazione vera degli oggetti.
func (s *Service) Storing() bool {
	_, discard := s.o.Ingestor.(ghconn.DiscardIngestor)
	return !discard
}

// WaitIdle aspetta la fine delle sincronizzazioni avviate in background (test, arresto).
func (s *Service) WaitIdle() { s.wg.Wait() }

// ---------------------------------------------------------------------
// Configurazione
// ---------------------------------------------------------------------

// Config è la configurazione salvata in integrations.config (mai segreti).
type Config struct {
	BaseURL            string   `json:"base_url"`
	Owners             []string `json:"owners,omitempty"`
	Repositories       []string `json:"repositories,omitempty"`
	IntervalMinutes    int      `json:"interval_minutes"`
	ProfileID          string   `json:"profile_id,omitempty"`
	VerdictCheck       string   `json:"verdict_check,omitempty"`
	ReleaseEnvironment string   `json:"release_environment,omitempty"`
	PrivateNetwork     bool     `json:"private_network,omitempty"`
	CACertificate      string   `json:"ca_certificate,omitempty"`
	IncludeArchived    bool     `json:"include_archived,omitempty"`
	// UpdateAuthors: autori in più (oltre a renovate[bot] e dependabot[bot]) delle pull request
	// che diventano aggiornamenti delle dipendenze, per esempio l'utente del Renovate self-hosted.
	UpdateAuthors []string `json:"update_authors,omitempty"`
}

type secrets struct {
	Token         string `json:"token,omitempty"`
	WebhookSecret string `json:"webhook_secret,omitempty"`
}

func secretContext(id string) string { return "integration:" + id }

// Input crea o modifica un'integrazione. I segreti: assenti o vuoti = invariati.
type Input struct {
	Name               string   `json:"name"`
	Active             *bool    `json:"active"`
	BaseURL            string   `json:"base_url"`
	Owners             []string `json:"owners"`
	Repositories       []string `json:"repositories"`
	Token              string   `json:"token"`
	WebhookSecret      string   `json:"webhook_secret"`
	RemoveWebhook      bool     `json:"remove_webhook_secret"`
	IntervalMinutes    int      `json:"interval_minutes"`
	ProfileID          string   `json:"profile_id"`
	VerdictCheck       string   `json:"verdict_check"`
	ReleaseEnvironment string   `json:"release_environment"`
	PrivateNetwork     bool     `json:"private_network"`
	CACertificate      string   `json:"ca_certificate"`
	IncludeArchived    bool     `json:"include_archived"`
	UpdateAuthors      []string `json:"update_authors"`
}

var (
	ownerRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	envRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,39}$`)
)

func (s *Service) policy(c Config) ghapi.Policy {
	switch {
	case s.o.Dev:
		return ghapi.Any
	case c.PrivateNetwork && s.o.AllowPrivate:
		return ghapi.Private
	}
	return ghapi.Public
}

// splitList separa su virgole, spazi e a capo, senza doppioni.
func splitList(in []string, fold bool) []string {
	var out []string
	for _, o := range in {
		for _, part := range strings.FieldsFunc(o, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
			part = strings.Trim(part, "/")
			if part != "" && !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, part) }) {
				out = append(out, part)
			}
		}
	}
	return out
}

// Integration è un'integrazione come appare nella configurazione (mai i segreti).
type Integration struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Active           bool              `json:"active"`
	Config           Config            `json:"config"`
	HasToken         bool              `json:"has_token"`
	HasWebhookSecret bool              `json:"has_webhook_secret"`
	WebhookPath      string            `json:"webhook_path"`
	ProfileName      *string           `json:"profile_name"`
	ProfileVersion   *int              `json:"profile_version"`
	Repos            ghconn.RepoCounts `json:"repos"`
	Sync             SyncState         `json:"sync"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// SyncState è lo stato della sincronizzazione di un'integrazione.
type SyncState struct {
	NextRunAt      *time.Time       `json:"next_run_at"`
	Running        bool             `json:"running"`
	LastStartedAt  *time.Time       `json:"last_started_at"`
	LastFinishedAt *time.Time       `json:"last_finished_at"`
	LastStatus     *string          `json:"last_status"`
	LastError      *string          `json:"last_error"`
	RateLimit      *ghapi.RateLimit `json:"rate_limit"`
}

func audited(ctx context.Context, tx pgx.Tx, a Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

func (s *Service) integrationOf(r giteasql.IntegrationsRow) (*Integration, secrets, error) {
	it := Integration{ID: r.ID, Name: r.Name, Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ProfileName: r.ProfileName,
		Repos: ghconn.RepoCounts{Total: int(r.ReposTotal), Confirmed: int(r.ReposConfirmed), Suggested: int(r.ReposSuggested), Ignored: int(r.ReposIgnored)},
		Sync: SyncState{NextRunAt: r.NextRunAt, Running: r.Running, LastStartedAt: r.LastStartedAt, LastFinishedAt: r.LastFinishedAt,
			LastStatus: r.LastStatus, LastError: r.LastError}}
	if r.ProfileVersion != nil {
		v := int(*r.ProfileVersion)
		it.ProfileVersion = &v
	}
	sealed := r.SecretEnc
	_ = json.Unmarshal(r.Config, &it.Config)
	if len(r.RateLimit) > 0 {
		var rl ghapi.RateLimit
		if json.Unmarshal(r.RateLimit, &rl) == nil {
			it.Sync.RateLimit = &rl
		}
	}
	var sec secrets
	if len(sealed) > 0 {
		plain, err := s.o.Box.Open(sealed, secretContext(it.ID))
		if err != nil {
			return nil, secrets{}, fmt.Errorf("segreti dell'integrazione %s: %w", it.ID, err)
		}
		_ = json.Unmarshal(plain, &sec)
	}
	it.HasToken, it.HasWebhookSecret = sec.Token != "", sec.WebhookSecret != ""
	it.WebhookPath = "/api/v1/devsecops/gitea/webhook/" + it.ID
	return &it, sec, nil
}

// List elenca le integrazioni Gitea del tenant.
func (s *Service) List(ctx context.Context, tenantID string) ([]Integration, error) {
	out := []Integration{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := giteasql.New(tx).Integrations(ctx, nil)
		if err != nil {
			return err
		}
		for _, r := range rows {
			it, _, err := s.integrationOf(r)
			if err != nil {
				return err
			}
			out = append(out, *it)
		}
		return nil
	})
	return out, err
}

// Get restituisce un'integrazione.
func (s *Service) Get(ctx context.Context, tenantID, id string) (*Integration, error) {
	var it *Integration
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, _, err = s.load(ctx, tx, id)
		return err
	})
	return it, err
}

func (s *Service) load(ctx context.Context, tx pgx.Tx, id string) (*Integration, secrets, error) {
	if !validID(id) {
		return nil, secrets{}, ErrNotFound
	}
	rows, err := giteasql.New(tx).Integrations(ctx, &id)
	if err != nil {
		return nil, secrets{}, err
	}
	if len(rows) == 0 {
		return nil, secrets{}, ErrNotFound
	}
	return s.integrationOf(rows[0])
}

func (s *Service) checkProfile(ctx context.Context, tx pgx.Tx, id string) error {
	if id == "" {
		return nil
	}
	ok, err := giteasql.New(tx).ProfileExists(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("profile_id", "profilo inesistente")
	}
	return nil
}

func (s *Service) seal(id string, sec secrets) ([]byte, error) {
	b, _ := json.Marshal(sec)
	return s.o.Box.Seal(b, secretContext(id))
}

// Create crea un'integrazione Gitea.
func (s *Service) Create(ctx context.Context, a Actor, in Input) (string, error) {
	c, sec, err := s.clean(&in, secrets{})
	if err != nil {
		return "", err
	}
	id := db.NewID()
	sealed, err := s.seal(id, sec)
	if err != nil {
		return "", err
	}
	active := in.Active == nil || *in.Active
	cfg, _ := json.Marshal(c)
	err = s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := giteasql.New(tx)
		n, err := q.CountIntegrations(ctx)
		if err != nil {
			return err
		}
		if n >= 20 {
			return invalid("name", "al massimo 20 integrazioni Gitea per organizzazione")
		}
		if err := s.checkProfile(ctx, tx, c.ProfileID); err != nil {
			return err
		}
		if err := q.InsertIntegration(ctx, giteasql.InsertIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		if err := q.InsertSyncState(ctx, id); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.gitea.create", "integration", id, auditConfig(c, sec))
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func auditConfig(c Config, sec secrets) configAudit {
	return configAudit{BaseURL: c.BaseURL, Owners: c.Owners, Repositories: c.Repositories, IntervalMinutes: c.IntervalMinutes,
		ProfileID: c.ProfileID, PrivateNetwork: c.PrivateNetwork, Webhook: sec.WebhookSecret != "", CA: c.CACertificate != ""}
}

// Update modifica un'integrazione; i segreti non indicati restano.
func (s *Service) Update(ctx context.Context, a Actor, id string, in Input) error {
	return s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cur, prev, err := s.load(ctx, tx, id)
		if err != nil {
			return err
		}
		c, sec, err := s.clean(&in, prev)
		if err != nil {
			return err
		}
		if err := s.checkProfile(ctx, tx, c.ProfileID); err != nil {
			return err
		}
		sealed, err := s.seal(id, sec)
		if err != nil {
			return err
		}
		active := cur.Active
		if in.Active != nil {
			active = *in.Active
		}
		cfg, _ := json.Marshal(c)
		q := giteasql.New(tx)
		if err := q.UpdateIntegration(ctx, giteasql.UpdateIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		if err := q.RescheduleSync(ctx, giteasql.RescheduleSyncParams{IntegrationID: id, IntervalMinutes: int32(c.IntervalMinutes)}); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.gitea.update", "integration", id, updateAudit{configAudit: auditConfig(c, sec), Active: active,
			SecretsChanged: in.Token != "" || in.WebhookSecret != "" || in.RemoveWebhook})
	})
}

// Delete cancella un'integrazione con i suoi repository e lo stato (gli oggetti già
// consegnati al modulo devsecops restano: sono storia).
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	return s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		name, err := giteasql.New(tx).DeleteIntegration(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.gitea.delete", "integration", id, ghconn.DeletedAudit{Name: name})
	})
}

// GenerateWebhookSecret crea un nuovo segreto del webhook e lo restituisce una volta.
func (s *Service) GenerateWebhookSecret(ctx context.Context, a Actor, id string) (string, error) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	secret := "gtwh_" + base64.RawURLEncoding.EncodeToString(b)
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		_, prev, err := s.load(ctx, tx, id)
		if err != nil {
			return err
		}
		prev.WebhookSecret = secret
		sealed, err := s.seal(id, prev)
		if err != nil {
			return err
		}
		if err := giteasql.New(tx).SetIntegrationSecrets(ctx, giteasql.SetIntegrationSecretsParams{ID: id, SecretEnc: sealed}); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.gitea.webhook_secret", "integration", id, nil)
	})
	return secret, err
}

// ---------------------------------------------------------------------
// Client e prova di connessione
// ---------------------------------------------------------------------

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
	s.clients[key] = c
	return c, nil
}

func (s *Service) client(c Config, sec secrets) (*giteaapi.Client, error) {
	hc, err := s.httpClient(s.policy(c), c.CACertificate)
	if err != nil {
		return nil, err
	}
	return giteaapi.New(giteaapi.Options{BaseURL: c.BaseURL, Token: sec.Token, HTTP: hc, MaxWait: s.o.MaxWait, Sleep: s.o.Sleep, Now: s.o.Now})
}

func validID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
}

func systemActor(a Actor) engine.Actor {
	return engine.Actor{AccountID: a.AccountID, MemberID: a.MemberID, IP: a.IP, Permissions: []string{"*"}}
}

// definitionFor legge la definizione corrente del profilo di un'integrazione (nil se
// l'integrazione non ha profilo).
func definitionFor(ctx context.Context, tx pgx.Tx, profileID string) (*profile.Definition, int, error) {
	if profileID == "" {
		return nil, 0, nil
	}
	cur, err := giteasql.New(tx).ProfileDefinition(ctx, profileID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	def, err := profile.Parse(cur.Definition)
	if err != nil {
		return nil, 0, err
	}
	return def, int(cur.CurrentVersion), nil
}
