// Package github è il connettore GitHub e GitHub Enterprise Server di DevSecOps, fase 1.
// Legge da GitHub, con il profilo di pipeline, ciò che le
// pipeline producono e lo consegna al modulo devsecops come oggetti del contratto neutro
// (contract.Ingestor). Non scrive mai su GitHub.
//
//   - Integrazione (tabella integrations, kind github): URL base, organizzazioni, GitHub
//     App o token, intervallo, profilo, rete interna. Segreti cifrati con la chiave
//     applicativa, mai restituiti (service.go).
//   - Scoperta dei repository e proposta di associazione alle applicazioni del catalogo,
//     confermata da interfaccia (repos.go, match.go).
//   - Sincronizzazione incrementale con cursori per repository, job in-process e
//     "Sincronizza ora", limiti di velocità rispettati (sync.go).
//   - Profili di pipeline versionati, export e import, anteprima (profiles.go, preview.go).
//   - Webhook in ingresso firmati che avviano sincronizzazioni mirate (webhook.go).
package github

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
)

// Kind è il tipo dell'integrazione nella tabella integrations.
const Kind = "github"

// Error è un errore da mostrare così com'è.
type Error struct {
	Status int
	Code   string
	Field  string
	Msg    string
	// Problems sono gli errori di validazione di un profilo.
	Problems []profile.Problem
}

// Error restituisce il messaggio già pronto da mostrare, in italiano.
func (e *Error) Error() string { return e.Msg }

func invalid(field, msg string) error {
	return &Error{Status: 422, Code: "validation", Field: field, Msg: msg}
}

var (
	// ErrNotFound: l'integrazione GitHub non esiste nell'organizzazione (404).
	ErrNotFound = &Error{Status: 404, Code: "integration.not_found", Msg: "integrazione inesistente"}
	// ErrRepoNotFound: il repository non è tra quelli letti dall'integrazione (404).
	ErrRepoNotFound = &Error{Status: 404, Code: "repository.not_found", Msg: "repository inesistente"}
	// ErrBusy: per questa integrazione c'è già una sincronizzazione in corso (409): non se ne avvia una seconda.
	ErrBusy = &Error{Status: 409, Code: "sync.running", Msg: "una sincronizzazione di questa integrazione è già in corso"}
)

// Actor è chi configura o avvia (amministratore del tenant).
type Actor struct {
	TenantID  string
	AccountID string
	MemberID  string
	IP        netip.Addr
}

// Options configura il servizio.
type Options struct {
	// Directory locale facoltativa delle impronte numeriche di Discovery.
	IndexDir string
	DB       *db.DB
	Box      *secretbox.Box
	// Ingestor salva gli oggetti del contratto (modulo devsecops); nil = DiscardIngestor.
	Ingestor contract.Ingestor
	// Dev toglie la protezione SSRF (http e indirizzi locali: il finto GitHub di sviluppo).
	Dev bool
	// AllowPrivate è il consenso dell'operatore alle reti interne
	// (REGIA_CONNECTOR_ALLOW_PRIVATE): senza, l'opzione «Rete interna» delle
	// integrazioni non si può attivare.
	AllowPrivate bool
	Log          *slog.Logger
	// Timeout di una risposta di GitHub (default 30 s).
	Timeout time.Duration
	// MaxWait è l'attesa massima per un limite di velocità (default 60 s).
	MaxWait time.Duration
	// Sleep e Now si sostituiscono nei test.
	Sleep func(context.Context, time.Duration) error
	Now   func() time.Time
}

// Service gestisce le integrazioni GitHub di tutti i tenant.
type Service struct {
	index       sourceIndex
	publicTrees []publicTree         // immutable metadata only, never repository contents
	publicUse   map[string]publicUse // organizzazione → richieste all'API pubblica nell'ora in corso
	o           Options
	tokens      *ghapi.TokenCache
	mu          sync.Mutex
	clients     map[string]*http.Client // politica + CA → client HTTP condiviso
	caps        map[string]capEntry     // integrazione → può aprire pull request (adopt.go)
	// manifests: le App in creazione con il manifest (manifest.go), per un'ora.
	manifests map[string]*manifestState
	wg        sync.WaitGroup
}

// New crea il servizio. Senza indicazioni usa una chiave dei segreti casuale (valida solo per il processo), il log predefinito, 30 s di attesa per risposta e DiscardIngestor.
func New(o Options) *Service {
	if o.Box == nil {
		o.Box = secretbox.Random()
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Ingestor == nil {
		o.Ingestor = DiscardIngestor{}
	}
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	s := &Service{o: o, tokens: ghapi.NewTokenCache(), clients: map[string]*http.Client{}, caps: map[string]capEntry{}}
	s.index.initCache(o)
	return s
}

// AllowPrivate dice se l'operatore consente le reti interne.
func (s *Service) AllowPrivate() bool { return s.o.AllowPrivate || s.o.Dev }

// Dev dice se la protezione SSRF è spenta (modalità sviluppo).
func (s *Service) Dev() bool { return s.o.Dev }

// Storing dice se c'è un'archiviazione vera degli oggetti (non DiscardIngestor).
func (s *Service) Storing() bool {
	_, discard := s.o.Ingestor.(DiscardIngestor)
	return !discard
}

// TokenCache è la cache dei token di installazione (per i test).
func (s *Service) TokenCache() *ghapi.TokenCache { return s.tokens }

// WaitIdle aspetta la fine delle sincronizzazioni avviate in background (test, arresto).
func (s *Service) WaitIdle() { s.wg.Wait() }

// ---------------------------------------------------------------------
// Configurazione
// ---------------------------------------------------------------------

// Integration è un'integrazione come appare nella configurazione (mai i segreti).
type Integration struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Active           bool   `json:"active"`
	Config           Config `json:"config"`
	HasToken         bool   `json:"has_token"`
	HasPrivateKey    bool   `json:"has_private_key"`
	HasWebhookSecret bool   `json:"has_webhook_secret"`
	// AppPending: la App di lettura è creata (manifest) ma non ancora installata.
	AppPending bool `json:"app_pending"`
	// Actions: stato della App «azioni»: none, pending (da installare), ready.
	Actions string `json:"actions_app"`
	// Indirizzi per installare le App create da Regia (vuoti se non ce ne sono).
	AppInstallURL     string     `json:"app_install_url,omitempty"`
	ActionsInstallURL string     `json:"actions_install_url,omitempty"`
	WebhookPath       string     `json:"webhook_path"`
	ProfileName       *string    `json:"profile_name"`
	ProfileVersion    *int       `json:"profile_version"`
	Repositories      RepoCounts `json:"repositories"`
	Sync              SyncState  `json:"sync"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// RepoCounts riassume i repository scoperti.
type RepoCounts struct {
	Total     int `json:"total"`
	Confirmed int `json:"confirmed"`
	Suggested int `json:"suggested"`
	Ignored   int `json:"ignored"`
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

// audited scrive nel registro l'azione con i suoi dati tipizzati (nil: nessun dato).
func audited(ctx context.Context, tx pgx.Tx, a Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

func (s *Service) scanIntegration(r githubsql.ListIntegrationsRow) (*Integration, secrets, error) {
	it := Integration{ID: r.ID, Name: r.Name, Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ProfileName: r.ProfileName,
		ProfileVersion: integrationProfileVersion(r.ProfileVersion),
		Repositories:   RepoCounts{Total: int(r.RepoTotal), Confirmed: int(r.RepoConfirmed), Suggested: int(r.RepoSuggested), Ignored: int(r.RepoIgnored)},
		Sync: SyncState{NextRunAt: r.NextRunAt, Running: r.Running, LastStartedAt: r.LastStartedAt, LastFinishedAt: r.LastFinishedAt,
			LastStatus: r.LastStatus, LastError: r.LastError}}
	cfg, sealed, rate := r.Config, r.SecretEnc, r.RateLimit
	_ = json.Unmarshal(cfg, &it.Config)
	if len(rate) > 0 {
		var r ghapi.RateLimit
		if json.Unmarshal(rate, &r) == nil {
			it.Sync.RateLimit = &r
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
	it.HasToken, it.HasPrivateKey, it.HasWebhookSecret = sec.Token != "", sec.PrivateKey != "", sec.WebhookSecret != ""
	it.AppPending = it.Config.AppID != "" && it.Config.InstallationID == "" && sec.PrivateKey != ""
	switch {
	case it.Config.ActionsReady() && sec.ActionsPrivateKey != "":
		it.Actions = "ready"
	case it.Config.ActionsAppID != "" && sec.ActionsPrivateKey != "":
		it.Actions = "pending"
	default:
		it.Actions = "none"
	}
	if it.Config.AuthMode == "app" || it.AppPending {
		it.AppInstallURL = InstallURL(it.Config, ManifestRead)
	}
	if it.Actions != "none" {
		it.ActionsInstallURL = InstallURL(it.Config, ManifestActions)
	}
	it.WebhookPath = "/api/v1/devsecops/github/webhook/" + it.ID
	return &it, sec, nil
}

// integrationProfileVersion porta la versione del profilo, letta dal database, nel tipo dell'integrazione.
func integrationProfileVersion(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

// List elenca le integrazioni GitHub del tenant.
func (s *Service) List(ctx context.Context, tenantID string) ([]Integration, error) {
	out := []Integration{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := githubsql.New(tx).ListIntegrations(ctx, nil)
		if err != nil {
			return err
		}
		for _, r := range rows {
			it, _, err := s.scanIntegration(r)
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
	rows, err := githubsql.New(tx).ListIntegrations(ctx, &id)
	if err != nil {
		return nil, secrets{}, err
	}
	if len(rows) == 0 {
		return nil, secrets{}, ErrNotFound
	}
	return s.scanIntegration(rows[0])
}

func (s *Service) checkProfile(ctx context.Context, tx pgx.Tx, id string) error {
	if id == "" {
		return nil
	}
	ok, err := githubsql.New(tx).PipelineProfileExists(ctx, id)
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

// Create crea un'integrazione GitHub.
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
		q := githubsql.New(tx)
		n, err := q.CountIntegrations(ctx)
		if err != nil {
			return err
		}
		if n >= 20 {
			return invalid("name", "al massimo 20 integrazioni GitHub per organizzazione")
		}
		if err := s.checkProfile(ctx, tx, c.ProfileID); err != nil {
			return err
		}
		if err := q.InsertIntegration(ctx, githubsql.InsertIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		if err := q.InsertSyncState(ctx, id); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.github.create", "integration", id, auditConfig(c, sec))
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func auditConfig(c Config, sec secrets) githubConfigAudit {
	return githubConfigAudit{BaseURL: c.BaseURL, Owners: c.Owners, AuthMode: c.AuthMode, AppID: c.AppID, InstallationID: c.InstallationID,
		IntervalMinutes: c.IntervalMinutes, ProfileID: c.ProfileID, PrivateNetwork: c.PrivateNetwork, Webhook: sec.WebhookSecret != "",
		CA: c.CACertificate != "", ActionsAppID: c.ActionsAppID, ActionsInstallationID: c.ActionsInstallationID}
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
		// La App «azioni» e il nome breve della App si cambiano solo con il manifest (manifest.go).
		c.ActionsAppID, c.ActionsAppSlug, c.ActionsInstallationID = cur.Config.ActionsAppID, cur.Config.ActionsAppSlug, cur.Config.ActionsInstallationID
		if c.AuthMode == "app" && c.AppID == cur.Config.AppID {
			c.AppSlug = cur.Config.AppSlug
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
		q := githubsql.New(tx)
		if err := q.UpdateIntegration(ctx, githubsql.UpdateIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		// Un nuovo intervallo vale dalla prossima esecuzione; clean lo ha già limitato a 5-1440 minuti.
		if err := q.PullSyncForward(ctx, githubsql.PullSyncForwardParams{IntegrationID: id, Minutes: int32(c.IntervalMinutes)}); err != nil {
			return err
		}
		s.tokens.Forget(id)
		p := auditConfig(c, sec)
		changed := in.Token != "" || in.PrivateKey != "" || in.WebhookSecret != "" || in.RemoveWebhook
		p.Active, p.SecretsChanged = &active, &changed
		return audited(ctx, tx, a, "devsecops.github.update", "integration", id, p)
	})
}

// Delete cancella un'integrazione con i suoi repository e lo stato (gli oggetti già
// consegnati al modulo devsecops restano: sono storia).
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		n, err := githubsql.New(tx).DeleteIntegration(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return audited(ctx, tx, a, "devsecops.github.delete", "integration", id, nil)
	})
	if err == nil {
		s.tokens.Forget(id)
	}
	return err
}

// GenerateWebhookSecret crea un nuovo segreto del webhook e lo restituisce una volta.
func (s *Service) GenerateWebhookSecret(ctx context.Context, a Actor, id string) (string, error) {
	secret := randomSecret()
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
		if err := githubsql.New(tx).UpdateIntegrationSecret(ctx, githubsql.UpdateIntegrationSecretParams{ID: id, SecretEnc: sealed}); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.github.webhook_secret", "integration", id, nil)
	})
	return secret, err
}

// ---------------------------------------------------------------------
// Client e prova di connessione
// ---------------------------------------------------------------------

func randomSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return "whsec_" + base64.RawURLEncoding.EncodeToString(b)
}

// validID dice se s è un UUID (gli id arrivano dai percorsi delle richieste).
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

// systemActor è l'attore con cui il connettore consegna gli oggetti al modulo devsecops.
func systemActor(a Actor) engine.Actor {
	return engine.Actor{AccountID: a.AccountID, MemberID: a.MemberID, IP: a.IP, Permissions: []string{"*"}}
}
