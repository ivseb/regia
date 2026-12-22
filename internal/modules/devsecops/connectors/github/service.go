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
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/telemetry"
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

func (e *Error) Error() string { return e.Msg }

func invalid(field, msg string) error {
	return &Error{Status: 422, Code: "validation", Field: field, Msg: msg}
}

var (
	ErrNotFound     = &Error{Status: 404, Code: "integration.not_found", Msg: "integrazione inesistente"}
	ErrRepoNotFound = &Error{Status: 404, Code: "repository.not_found", Msg: "repository inesistente"}
	ErrBusy         = &Error{Status: 409, Code: "sync.running", Msg: "una sincronizzazione di questa integrazione è già in corso"}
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

// Config è la configurazione salvata in integrations.config (mai segreti).
type Config struct {
	BaseURL        string   `json:"base_url"`
	Owners         []string `json:"owners"`
	AuthMode       string   `json:"auth_mode"` // app | token
	AppID          string   `json:"app_id,omitempty"`
	InstallationID string   `json:"installation_id,omitempty"`
	// AppSlug è il nome breve della App nell'URL di GitHub (App create con il manifest): serve al
	// collegamento «Installa la App».
	AppSlug            string   `json:"app_slug,omitempty"`
	IntervalMinutes    int      `json:"interval_minutes"`
	ProfileID          string   `json:"profile_id,omitempty"`
	VerdictCheck       string   `json:"verdict_check,omitempty"`
	ReleaseEnvironment string   `json:"release_environment,omitempty"`
	GitOpsRepositories []string `json:"gitops_repositories,omitempty"`
	PrivateNetwork     bool     `json:"private_network,omitempty"`
	CACertificate      string   `json:"ca_certificate,omitempty"`
	IncludeArchived    bool     `json:"include_archived,omitempty"`
	// UpdateAuthors sono gli autori, oltre a renovate[bot] e dependabot[bot], delle cui pull
	// request aperte il connettore fa aggiornamenti delle dipendenze (per esempio il bot di un
	// Renovate self-hosted).
	UpdateAuthors []string `json:"update_authors,omitempty"`
	// La GitHub App facoltativa «Regia (azioni)» (manifest.go): «Actions», «Contents», «Pull
	// requests» e «Workflows» in scrittura, installata solo sui repository scelti. Avvia le
	// operazioni e apre le pull request di adozione e di Renovate; la App di lettura resta com'è.
	// La chiave privata sta tra i segreti. Installation ID vuoto: creata ma non ancora installata.
	ActionsAppID          string `json:"actions_app_id,omitempty"`
	ActionsAppSlug        string `json:"actions_app_slug,omitempty"`
	ActionsInstallationID string `json:"actions_installation_id,omitempty"`
}

// ActionsReady dice se la App «azioni» è creata e installata.
func (c Config) ActionsReady() bool { return c.ActionsAppID != "" && c.ActionsInstallationID != "" }

// secrets sono i segreti, cifrati insieme in integrations.secret_enc.
type secrets struct {
	Token         string `json:"token,omitempty"`
	PrivateKey    string `json:"private_key,omitempty"`
	WebhookSecret string `json:"webhook_secret,omitempty"`
	// ActionsPrivateKey è la chiave della App «azioni».
	ActionsPrivateKey string `json:"actions_private_key,omitempty"`
}

func secretContext(id string) string { return "integration:" + id }

// Input crea o modifica un'integrazione. I segreti: assenti o vuoti = invariati.
type Input struct {
	Name               string   `json:"name"`
	Active             *bool    `json:"active"`
	BaseURL            string   `json:"base_url"`
	Owners             []string `json:"owners"`
	AuthMode           string   `json:"auth_mode"`
	AppID              string   `json:"app_id"`
	InstallationID     string   `json:"installation_id"`
	Token              string   `json:"token"`
	PrivateKey         string   `json:"private_key"`
	WebhookSecret      string   `json:"webhook_secret"`
	RemoveWebhook      bool     `json:"remove_webhook_secret"`
	IntervalMinutes    int      `json:"interval_minutes"`
	ProfileID          string   `json:"profile_id"`
	VerdictCheck       string   `json:"verdict_check"`
	ReleaseEnvironment string   `json:"release_environment"`
	GitOpsRepositories []string `json:"gitops_repositories"`
	PrivateNetwork     bool     `json:"private_network"`
	CACertificate      string   `json:"ca_certificate"`
	IncludeArchived    bool     `json:"include_archived"`
	UpdateAuthors      []string `json:"update_authors"`
	// pendingInstall: App appena creata con il manifest, installation ID in arrivo (manifest.go).
	pendingInstall bool
}

var (
	ownerRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	numRe   = regexp.MustCompile(`^[0-9]{1,20}$`)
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

// cleanOwners spezza l'elenco delle organizzazioni, ne controlla i nomi e toglie i doppi (senza badare alle maiuscole).
func cleanOwners(list []string) ([]string, error) {
	var owners []string
	for _, o := range list {
		for _, part := range strings.FieldsFunc(o, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
			if !ownerRe.MatchString(part) {
				return owners, invalid("owners", "nome di organizzazione non valido: "+part)
			}
			if !slices.ContainsFunc(owners, func(x string) bool { return strings.EqualFold(x, part) }) {
				owners = append(owners, part)
			}
		}
	}
	return owners, nil
}

// cleanGitOpsRepositories controlla i repository GitOps (organizzazione/nome) e toglie i doppi.
func cleanGitOpsRepositories(list []string) ([]string, error) {
	var repos []string
	for _, r := range list {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		o, n, ok := strings.Cut(r, "/")
		if !ok || !ownerRe.MatchString(o) || n == "" || strings.ContainsAny(n, "/ ") || len(n) > 100 {
			return repos, invalid("gitops_repositories", "repository GitOps non valido: "+r+" (serve organizzazione/nome)")
		}
		if !slices.Contains(repos, r) {
			repos = append(repos, r)
		}
	}
	return repos, nil
}

// cleanSecrets applica ai segreti salvati token, chiave privata e segreto del webhook ricevuti,
// e controlla che il metodo di autenticazione scelto abbia ciò che gli serve.
func cleanSecrets(in *Input, c *Config, prev secrets) (secrets, error) {
	sec := prev
	if t := strings.TrimSpace(in.Token); t != "" {
		if len(t) > 500 || strings.ContainsAny(t, " \n\t") {
			return prev, invalid("token", "token non valido")
		}
		sec.Token = t
	}
	if k := strings.TrimSpace(in.PrivateKey); k != "" {
		if len(k) > 20000 {
			return prev, invalid("private_key", "chiave troppo lunga")
		}
		if _, err := ghapi.ParsePrivateKey(k); err != nil {
			return prev, invalid("private_key", err.Error())
		}
		sec.PrivateKey = k + "\n"
	}
	if w := in.WebhookSecret; w != "" {
		if len(w) < 16 || len(w) > 200 {
			return prev, invalid("webhook_secret", "il segreto del webhook va da 16 a 200 caratteri")
		}
		sec.WebhookSecret = w
	}
	if in.RemoveWebhook {
		sec.WebhookSecret = ""
	}
	switch c.AuthMode {
	case "app":
		if !numRe.MatchString(c.AppID) {
			return prev, invalid("app_id", "serve l'App ID (un numero, nella pagina della App)")
		}
		if !numRe.MatchString(c.InstallationID) && !(in.pendingInstall && c.InstallationID == "") {
			return prev, invalid("installation_id", "serve l'installation ID (un numero, nell'URL dell'installazione)")
		}
		if sec.PrivateKey == "" {
			return prev, invalid("private_key", "serve la chiave privata della App (file .pem)")
		}
		sec.Token = "" // un segreto che non si usa non si conserva
	case "token":
		c.AppID, c.InstallationID = "", ""
		if sec.Token == "" {
			return prev, invalid("token", "serve il token")
		}
		sec.PrivateKey = ""
	default:
		return prev, invalid("auth_mode", "scegli GitHub App o token")
	}
	return sec, nil
}

// normalizeInterval imposta l'intervallo predefinito (30 minuti) e rifiuta quelli fuori misura.
func normalizeInterval(c *Config) error {
	if c.IntervalMinutes == 0 {
		c.IntervalMinutes = 30
	}
	if c.IntervalMinutes < 5 || c.IntervalMinutes > 1440 {
		return invalid("interval_minutes", "intervallo tra 5 minuti e 24 ore")
	}
	return nil
}

// checkCACertificate rifiuta un certificato troppo lungo o che il client HTTP non sa usare (vuoto = nessun certificato).
func checkCACertificate(cert string) error {
	if cert == "" {
		return nil
	}
	if len(cert) > 20000 {
		return invalid("ca_certificate", "certificato troppo lungo")
	}
	if _, err := ghapi.NewHTTPClient(ghapi.Public, cert, time.Second); err != nil {
		return invalid("ca_certificate", err.Error())
	}
	return nil
}

// clean valida l'input e prepara configurazione e segreti (prev: quelli salvati).
func (s *Service) clean(in *Input, prev secrets) (Config, secrets, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return Config{}, prev, invalid("name", "serve un nome (al massimo 80 caratteri)")
	}
	c := Config{AuthMode: in.AuthMode, AppID: strings.TrimSpace(in.AppID), InstallationID: strings.TrimSpace(in.InstallationID),
		IntervalMinutes: in.IntervalMinutes, ProfileID: strings.TrimSpace(in.ProfileID), VerdictCheck: strings.TrimSpace(in.VerdictCheck),
		ReleaseEnvironment: strings.TrimSpace(in.ReleaseEnvironment), PrivateNetwork: in.PrivateNetwork,
		CACertificate: strings.TrimSpace(in.CACertificate), IncludeArchived: in.IncludeArchived}
	if c.PrivateNetwork && !s.AllowPrivate() {
		return c, prev, invalid("private_network", "l'operatore non ha consentito le reti interne ai connettori (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	base, err := ghapi.NormalizeBaseURL(in.BaseURL, s.policy(c))
	if err != nil {
		return c, prev, &Error{Status: 422, Code: "validation", Field: "base_url", Msg: err.Error()}
	}
	c.BaseURL = base
	if c.Owners, err = cleanOwners(in.Owners); err != nil {
		return c, prev, err
	}
	if len(c.Owners) == 0 || len(c.Owners) > 20 {
		return c, prev, invalid("owners", "indica da 1 a 20 organizzazioni da leggere")
	}
	if err = normalizeInterval(&c); err != nil {
		return c, prev, err
	}
	if c.ReleaseEnvironment != "" && !envRe.MatchString(c.ReleaseEnvironment) {
		return c, prev, invalid("release_environment", "nome di ambiente non valido (minuscole, cifre, - _ .)")
	}
	if len(c.VerdictCheck) > 100 {
		return c, prev, invalid("verdict_check", "nome del controllo troppo lungo")
	}
	if c.GitOpsRepositories, err = cleanGitOpsRepositories(in.GitOpsRepositories); err != nil {
		return c, prev, err
	}
	if len(c.GitOpsRepositories) > 20 {
		return c, prev, invalid("gitops_repositories", "al massimo 20 repository GitOps")
	}
	if err = checkCACertificate(c.CACertificate); err != nil {
		return c, prev, err
	}
	if c.ProfileID != "" && !validID(c.ProfileID) {
		return c, prev, invalid("profile_id", "profilo inesistente")
	}
	if c.UpdateAuthors, err = CleanUpdateAuthors(in.UpdateAuthors); err != nil {
		return c, prev, err
	}

	sec, err := cleanSecrets(in, &c, prev)
	if err != nil {
		return c, prev, err
	}
	return c, sec, nil
}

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
