package github

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/platform/db"
)

// GitHub App con un clic (manifest flow di GitHub,
// https://docs.github.com/apps/sharing-github-apps/registering-a-github-app-from-a-manifest).
//
//  1. Regia prepara il manifest: nome, permessi, indirizzi di ritorno e, se GitHub può
//     raggiungere Regia, il webhook. La persona lo manda a GitHub da una pagina di Regia
//     (StartManifest, ManifestPage) e conferma su GitHub.
//  2. GitHub rimanda a Regia con un codice monouso (redirect_url): Regia lo scambia per App ID,
//     chiave privata e segreto del webhook, li salva cifrati come gli altri segreti e manda la
//     persona a installare la App (CompleteManifest).
//  3. Dopo l'installazione GitHub rimanda a Regia con l'installation ID (setup_url): Regia
//     controlla che l'installazione sia di quella App e la attiva (CompleteInstall).
//
// Due App, separate come chiede il disegno delle operazioni:
//   - «lettura»: i permessi in sola lettura del connettore; diventa la credenziale
//     dell'integrazione (anche al posto di un token che c'era);
//   - «azioni», facoltativa: «Actions», «Contents», «Pull requests» e «Workflows» in scrittura,
//     da installare solo sui repository scelti. Avvia le operazioni quando l'azione del
//     catalogo non ha un token suo e apre le pull request di adozione e di Renovate.
//
// Lo stato tra un passo e l'altro sta in memoria per un'ora (legato alla persona e
// all'organizzazione): se Regia riparte nel mezzo si ricomincia. Dopo lo scambio del codice le
// credenziali sono già salvate nell'integrazione, e l'installazione si riconosce anche senza
// stato (provando le App delle integrazioni del tenant).

// Tipi di App.
const (
	ManifestRead    = "read"
	ManifestActions = "actions"
)

// ReadPermissions sono i permessi della App di lettura: quelli del connettore (vedi
// docs/devsecops-github.md) più «Pull requests» (PR unite, PR dei robot), «Actions» e
// «Commit statuses» (controlli quando i check run non bastano).
var ReadPermissions = map[string]string{"metadata": "read", "contents": "read", "deployments": "read", "checks": "read",
	"pull_requests": "read", "actions": "read", "statuses": "read"}

// ActionsPermissions sono i permessi della App «azioni». «Workflows» serve a scrivere i file in
// .github/workflows con le pull request di adozione.
var ActionsPermissions = map[string]string{"metadata": "read", "actions": "write", "contents": "write", "pull_requests": "write",
	"workflows": "write"}

// readEvents sono gli eventi del webhook della App di lettura (webhook.go).
var readEvents = []string{"release", "deployment_status", "check_suite", "push"}

const manifestTTL = time.Hour

type manifestState struct {
	tenantID, accountID string
	kind                string
	integrationID       string
	created             bool // integrazione nuova (nessuna prima)
	name                string
	apiBase, webBase    string
	cfg                 Config // rete e CA dell'integrazione, per parlare con GitHub
	owners              []string
	action              string
	manifest            []byte
	appName             string
	expires             time.Time
}

// ManifestInput chiede di creare una App.
type ManifestInput struct {
	Kind string `json:"kind"`
	// IntegrationID: l'integrazione da completare (obbligatoria per «azioni»; per «lettura» vuoto
	// = integrazione nuova).
	IntegrationID string `json:"integration_id"`
	// Per un'integrazione nuova: nome, URL base e account (organizzazione o utente).
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Owner   string `json:"owner"`
	// OwnerType: organization o user; vuoto = lo si chiede a GitHub, altrimenti organization.
	OwnerType string `json:"owner_type"`
}

// ManifestStart è dove mandare la persona: una pagina di Regia che spedisce il manifest a GitHub.
type ManifestStart struct {
	StartURL string `json:"start_url"`
	State    string `json:"state"`
	AppName  string `json:"app_name"`
	Owner    string `json:"owner"`
	// OwnerType: organization o user (decide la pagina di GitHub).
	OwnerType string `json:"owner_type"`
	// Webhook: GitHub potrà mandare gli eventi a Regia (indirizzo pubblico in https).
	Webhook bool `json:"webhook"`
}

var (
	errManifestState = &Error{Status: 400, Code: "github_app.state", Msg: "la richiesta di creazione della App è scaduta o non è tua: ricomincia da Regia"}
	errNotInstalled  = &Error{Status: 404, Code: "github_app.installation", Msg: "l'installazione non appartiene a nessuna App creata da Regia in questa organizzazione"}
)

func newState() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// webBase è l'indirizzo delle pagine di GitHub: da api.github.com a github.com, da
// https://ghe.azienda.it/api/v3 a https://ghe.azienda.it.
func webBase(apiBase string) string {
	u, err := url.Parse(strings.TrimRight(apiBase, "/"))
	if err != nil || u.Host == "" {
		return ""
	}
	if strings.EqualFold(u.Host, "api.github.com") {
		u.Host = "github.com"
	}
	u.Path = strings.TrimSuffix(u.Path, "/api/v3")
	u.RawQuery, u.Fragment = "", ""
	return strings.TrimRight(u.String(), "/")
}

// reachable dice se GitHub può raggiungere Regia all'indirizzo dato (https, non locale).
func reachable(base string) bool {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" {
		return false
	}
	h := u.Hostname()
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".test") {
		return false
	}
	if ip := net.ParseIP(h); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return false
	}
	return true
}

// appName è il nome proposto per la App: su github.com è unico in tutto GitHub e al massimo di
// 34 caratteri; la persona lo può cambiare nella pagina di GitHub.
func appName(kind, owner string) string {
	n := "Regia lettura " + owner
	if kind == ManifestActions {
		n = "Regia azioni " + owner
	}
	for utf8.RuneCountInString(n) > 34 {
		r := []rune(n)
		n = string(r[:34])
	}
	return strings.TrimSpace(n)
}

// buildManifest costruisce il manifest nella forma che GitHub si aspetta per creare una App: lo schema è del
// fornitore e le chiavi dei permessi cambiano da una App all'altra, perciò resta una mappa.
func buildManifest(kind, name, regiaBase, hookURL string, hook bool) []byte {
	m := map[string]any{
		"name":            name,
		"url":             regiaBase,
		"redirect_url":    regiaBase + "/api/v1/devsecops/github/app-manifest/callback",
		"setup_url":       regiaBase + "/api/v1/devsecops/github/app-manifest/setup",
		"setup_on_update": true,
		"public":          false,
	}
	if kind == ManifestActions {
		m["description"] = "Regia avvia le azioni consentite dalla sicurezza e apre le pull request che proponi. Installala solo sui repository scelti."
		m["default_permissions"] = ActionsPermissions
	} else {
		m["description"] = "Regia legge rilasci, deploy, controlli e pull request, in sola lettura."
		m["default_permissions"] = ReadPermissions
		m["hook_attributes"] = map[string]any{"url": hookURL, "active": hook}
		if hook {
			m["default_events"] = readEvents
		}
	}
	b, _ := json.Marshal(m)
	return b
}

func (s *Service) putState(st *manifestState) string {
	key := newState()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.manifests == nil {
		s.manifests = map[string]*manifestState{}
	}
	now := s.o.Now()
	for k, v := range s.manifests {
		if now.After(v.expires) {
			delete(s.manifests, k)
		}
	}
	st.expires = now.Add(manifestTTL)
	s.manifests[key] = st
	return key
}

func (s *Service) getState(a Actor, key string) (*manifestState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.manifests[key]
	if key == "" || st == nil || s.o.Now().After(st.expires) || st.tenantID != a.TenantID || st.accountID != a.AccountID {
		return nil, errManifestState
	}
	return st, nil
}

// StartManifest prepara il manifest della App e restituisce la pagina di Regia che lo manda a
// GitHub. regiaBase è l'indirizzo pubblico di Regia (REGIA_BASE_URL o quello della richiesta).
func (s *Service) StartManifest(ctx context.Context, a Actor, regiaBase string, in ManifestInput) (*ManifestStart, error) {
	regiaBase = strings.TrimRight(regiaBase, "/")
	st := &manifestState{tenantID: a.TenantID, accountID: a.AccountID, kind: in.Kind}
	var ownerType string
	switch in.Kind {
	case ManifestRead, ManifestActions:
	default:
		return nil, invalid("kind", "scegli la App di lettura o quella delle azioni")
	}
	if in.IntegrationID != "" {
		it, err := s.Get(ctx, a.TenantID, in.IntegrationID)
		if err != nil {
			return nil, err
		}
		st.integrationID, st.name, st.apiBase, st.owners, st.cfg = it.ID, it.Name, it.Config.BaseURL, it.Config.Owners, it.Config
	} else {
		if in.Kind == ManifestActions {
			return nil, invalid("integration_id", "la App delle azioni si aggiunge a un'integrazione che c'è già")
		}
		// Un'integrazione nuova: si crea dopo lo scambio del codice, con l'id già scelto (serve
		// all'indirizzo del webhook).
		name := strings.Join(strings.Fields(in.Name), " ")
		if name == "" {
			name = "GitHub"
		}
		if utf8.RuneCountInString(name) > 80 {
			return nil, invalid("name", "serve un nome (al massimo 80 caratteri)")
		}
		base := in.BaseURL
		if strings.TrimSpace(base) == "" {
			base = "https://api.github.com"
		}
		norm, err := ghapi.NormalizeBaseURL(base, s.policy(Config{}))
		if err != nil {
			return nil, &Error{Status: 422, Code: "validation", Field: "base_url", Msg: err.Error()}
		}
		owner := strings.TrimSpace(in.Owner)
		if !ownerRe.MatchString(owner) {
			return nil, invalid("owner", "indica l'organizzazione o l'account GitHub dei repository")
		}
		st.integrationID, st.created, st.name, st.apiBase, st.owners = db.NewID(), true, name, norm, []string{owner}
		st.cfg = Config{BaseURL: norm}
	}
	if len(st.owners) == 0 {
		return nil, invalid("owner", "l'integrazione non ha un'organizzazione da leggere")
	}
	st.webBase = webBase(st.apiBase)
	if st.webBase == "" {
		return nil, invalid("base_url", "URL base non valido")
	}
	owner := st.owners[0]
	switch in.OwnerType {
	case "organization", "user":
		ownerType = in.OwnerType
	default:
		ownerType = s.ownerType(ctx, st.cfg, owner)
	}
	hook := reachable(regiaBase)
	hookURL := regiaBase + "/api/v1/devsecops/github/webhook/" + st.integrationID
	st.appName = appName(in.Kind, owner)
	st.manifest = buildManifest(in.Kind, st.appName, regiaBase, hookURL, hook)
	if ownerType == "user" {
		st.action = st.webBase + "/settings/apps/new"
	} else {
		st.action = st.webBase + "/organizations/" + url.PathEscape(owner) + "/settings/apps/new"
	}
	key := s.putState(st)
	return &ManifestStart{StartURL: "/api/v1/devsecops/github/app-manifest/start?state=" + key, State: key, AppName: st.appName,
		Owner: owner, OwnerType: ownerType, Webhook: hook}, nil
}

// ownerType chiede a GitHub, senza credenziali, se l'account è un'organizzazione o un utente; se
// non risponde vale organization.
func (s *Service) ownerType(ctx context.Context, cfg Config, owner string) string {
	hc, err := s.httpClient(s.policy(cfg), cfg.CACertificate)
	if err != nil {
		return "organization"
	}
	cl, err := ghapi.New(ghapi.Options{BaseURL: cfg.BaseURL, HTTP: hc, Auth: ghapi.Auth{Mode: "none"}, MaxWait: time.Second, Now: s.o.Now})
	if err != nil {
		return "organization"
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var acc ghapi.Account
	if err := cl.Get(cctx, "/users/"+url.PathEscape(owner), nil, &acc); err == nil && strings.EqualFold(acc.Type, "User") {
		return "user"
	}
	return "organization"
}

// ManifestPage dà l'indirizzo della pagina di GitHub e il manifest da mandarle.
func (s *Service) ManifestPage(a Actor, key string) (action string, manifest []byte, name string, err error) {
	st, err := s.getState(a, key)
	if err != nil {
		return "", nil, "", err
	}
	return st.action + "?state=" + url.QueryEscape(key), st.manifest, st.appName, nil
}

// CompleteManifest scambia il codice con la App creata, salva le credenziali nell'integrazione
// (nuova o esistente) e restituisce l'indirizzo per installarla.
func (s *Service) CompleteManifest(ctx context.Context, a Actor, key, code string) (installURL string, integrationID string, err error) {
	st, err := s.getState(a, key)
	if err != nil {
		return "", "", err
	}
	hc, err := s.httpClient(s.policy(st.cfg), st.cfg.CACertificate)
	if err != nil {
		return "", "", err
	}
	cl, err := ghapi.New(ghapi.Options{BaseURL: st.apiBase, HTTP: hc, Auth: ghapi.Auth{Mode: "none"}, Now: s.o.Now, Sleep: s.o.Sleep})
	if err != nil {
		return "", "", err
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	app, err := cl.ConvertManifest(cctx, code)
	if err != nil {
		return "", "", &Error{Status: 502, Code: "github_app.conversion", Msg: "GitHub non ha consegnato la App: " + err.Error()}
	}
	key2 := strings.TrimSpace(app.PEM) + "\n"
	err = s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if st.created {
			return s.createFromManifest(ctx, tx, a, st, app, key2)
		}
		cur, sec, err := s.load(ctx, tx, st.integrationID)
		if err != nil {
			return err
		}
		c := cur.Config
		if st.kind == ManifestActions {
			c.ActionsAppID, c.ActionsAppSlug, c.ActionsInstallationID = app.AppID(), app.Slug, ""
			sec.ActionsPrivateKey = key2
		} else {
			// La nuova App vale dall'installazione: fino ad allora, se c'era un token, resta quello.
			c.AppID, c.AppSlug, c.InstallationID = app.AppID(), app.Slug, ""
			sec.PrivateKey = key2
			if app.WebhookSecret != "" {
				sec.WebhookSecret = app.WebhookSecret
			}
		}
		return s.saveConfig(ctx, tx, a, cur.ID, c, sec, nil, "devsecops.github.app_created", appCreatedAudit{Kind: st.kind, AppID: app.AppID(), Slug: app.Slug})
	})
	if err != nil {
		return "", "", err
	}
	s.tokens.Forget(st.integrationID)
	s.tokens.Forget("actions:" + st.integrationID)
	s.mu.Lock()
	st.expires = s.o.Now().Add(manifestTTL)
	s.mu.Unlock()
	return st.webBase + "/apps/" + url.PathEscape(app.Slug) + "/installations/new?state=" + url.QueryEscape(key), st.integrationID, nil
}

func (s *Service) createFromManifest(ctx context.Context, tx pgx.Tx, a Actor, st *manifestState, app *ghapi.ManifestApp, pem string) error {
	in := Input{Name: st.name, BaseURL: st.apiBase, Owners: st.owners, AuthMode: "app", AppID: app.AppID(), PrivateKey: pem,
		WebhookSecret: app.WebhookSecret, pendingInstall: true}
	c, sec, err := s.clean(&in, secrets{})
	if err != nil {
		return err
	}
	c.AppSlug = app.Slug
	q := githubsql.New(tx)
	n, err := q.CountIntegrations(ctx)
	if err != nil {
		return err
	}
	if n >= 20 {
		return invalid("name", "al massimo 20 integrazioni GitHub per organizzazione")
	}
	sealed, err := s.seal(st.integrationID, sec)
	if err != nil {
		return err
	}
	cfg, _ := json.Marshal(c)
	// Spenta finché la App non è installata: il job periodico non la prova.
	if err := q.InsertPendingIntegration(ctx, githubsql.InsertPendingIntegrationParams{ID: st.integrationID, Name: st.name, Config: cfg, SecretEnc: sealed}); err != nil {
		return err
	}
	if err := q.InsertSyncState(ctx, st.integrationID); err != nil {
		return err
	}
	p := auditConfig(c, sec)
	manifest := true
	p.Manifest = &manifest
	return audited(ctx, tx, a, "devsecops.github.create", "integration", st.integrationID, p)
}

// saveConfig salva configurazione e segreti già validati (active nil = invariata).
func (s *Service) saveConfig(ctx context.Context, tx pgx.Tx, a Actor, id string, c Config, sec secrets, active *bool, action string, payload any) error {
	sealed, err := s.seal(id, sec)
	if err != nil {
		return err
	}
	cfg, _ := json.Marshal(c)
	if err := githubsql.New(tx).SaveIntegrationConfig(ctx, githubsql.SaveIntegrationConfigParams{ID: id, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
		return err
	}
	return audited(ctx, tx, a, action, "integration", id, payload)
}

// installCand è una App di un'integrazione del tenant a cui potrebbe appartenere una nuova installazione.
type installCand struct {
	it   *Integration
	sec  secrets
	kind string
}

// rank ordina i candidati: 0 l'integrazione del manifest in corso, 1 quelle con un'installazione in attesa, 2 le altre.
func (c installCand) rank(prefer string) int {
	r := 2
	if c.it.ID == prefer {
		r = 0
	} else if (c.kind == ManifestRead && c.it.Config.InstallationID == "") || (c.kind == ManifestActions && c.it.Config.ActionsInstallationID == "") {
		r = 1
	}
	return r
}

// installCandidates elenca le App (di lettura e «azioni») con chiave privata nelle integrazioni recenti del tenant.
func (s *Service) installCandidates(ctx context.Context, a Actor) ([]installCand, error) {
	var cands []installCand
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := githubsql.New(tx).ListRecentIntegrations(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			it, sec, err := s.scanIntegration(githubsql.ListIntegrationsRow(r))
			if err != nil {
				return err
			}
			if it.Config.ActionsAppID != "" && sec.ActionsPrivateKey != "" {
				cands = append(cands, installCand{it, sec, ManifestActions})
			}
			if it.Config.AppID != "" && sec.PrivateKey != "" {
				cands = append(cands, installCand{it, sec, ManifestRead})
			}
		}
		return nil
	})
	return cands, err
}

// installationBelongsTo prova con le credenziali della App candidata se l'installazione le appartiene; ogni errore vale «no».
func (s *Service) installationBelongsTo(ctx context.Context, c installCand, installationID string) bool {
	appID, pem := c.it.Config.AppID, c.sec.PrivateKey
	if c.kind == ManifestActions {
		appID, pem = c.it.Config.ActionsAppID, c.sec.ActionsPrivateKey
	}
	cfg := c.it.Config
	cfg.AuthMode = "app"
	hc, err := s.httpClient(s.policy(cfg), cfg.CACertificate)
	if err != nil {
		return false
	}
	cl, err := ghapi.New(ghapi.Options{BaseURL: cfg.BaseURL, HTTP: hc, Now: s.o.Now, Sleep: s.o.Sleep,
		Auth: ghapi.Auth{Mode: "app", AppID: appID, InstallationID: installationID, PrivateKeyPEM: pem}})
	if err != nil {
		return false
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	_, ierr := cl.Installation(cctx)
	cancel()
	return ierr == nil
}

// CompleteInstall registra l'installazione: con lo stato del manifest, se c'è, altrimenti
// cercando tra le App delle integrazioni del tenant quella a cui l'installazione appartiene.
// Restituisce l'integrazione e il tipo di App.
func (s *Service) CompleteInstall(ctx context.Context, a Actor, key, installationID string) (integrationID, kind string, err error) {
	if !numRe.MatchString(installationID) {
		return "", "", &Error{Status: 400, Code: "github_app.installation", Msg: "installation ID mancante o non valido"}
	}
	prefer := ""
	if key != "" {
		if st, err := s.getState(a, key); err == nil {
			prefer = st.integrationID
		}
	}
	cands, err := s.installCandidates(ctx, a)
	if err != nil {
		return "", "", err
	}
	// Prima l'integrazione del manifest in corso, poi quelle con un'installazione in attesa.
	for pass := 0; pass <= 2; pass++ {
		for _, c := range cands {
			if c.rank(prefer) != pass || !s.installationBelongsTo(ctx, c, installationID) {
				continue
			}
			if err := s.activate(ctx, a, c.it.ID, c.kind, installationID); err != nil {
				return "", "", err
			}
			return c.it.ID, c.kind, nil
		}
	}
	return "", "", errNotInstalled
}

func (s *Service) activate(ctx context.Context, a Actor, id, kind, installationID string) error {
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cur, sec, err := s.load(ctx, tx, id)
		if err != nil {
			return err
		}
		c := cur.Config
		var active *bool
		if kind == ManifestActions {
			c.ActionsInstallationID = installationID
		} else {
			// Da qui la App sostituisce il token, che non si conserva più.
			c.AuthMode, c.InstallationID = "app", installationID
			sec.Token = ""
			on := true
			active = &on
		}
		return s.saveConfig(ctx, tx, a, id, c, sec, active, "devsecops.github.app_installed", appInstalledAudit{Kind: kind, InstallationID: installationID})
	})
	if err == nil {
		s.tokens.Forget(id)
		s.tokens.Forget("actions:" + id)
		s.mu.Lock()
		delete(s.caps, id)
		s.mu.Unlock()
	}
	return err
}

// RemoveActionsApp scollega la App «azioni» dall'integrazione (la App resta su GitHub: si
// disinstalla o si cancella là).
func (s *Service) RemoveActionsApp(ctx context.Context, a Actor, id string) error {
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cur, sec, err := s.load(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Config.ActionsAppID == "" {
			return nil
		}
		c := cur.Config
		old := c.ActionsAppID
		c.ActionsAppID, c.ActionsAppSlug, c.ActionsInstallationID = "", "", ""
		sec.ActionsPrivateKey = ""
		return s.saveConfig(ctx, tx, a, id, c, sec, nil, "devsecops.github.actions_app_removed", actionsAppRemovedAudit{AppID: old})
	})
	if err == nil {
		s.tokens.Forget("actions:" + id)
		s.mu.Lock()
		delete(s.caps, id)
		s.mu.Unlock()
	}
	return err
}

// actionsClient è il client della App «azioni» (errore se non è installata).
func (s *Service) actionsClient(it *Integration, sec secrets) (*ghapi.Client, error) {
	if !it.Config.ActionsReady() || sec.ActionsPrivateKey == "" {
		return nil, errors.New("la App «Regia (azioni)» non è installata")
	}
	cfg := it.Config
	cfg.AuthMode = "app"
	hc, err := s.httpClient(s.policy(cfg), cfg.CACertificate)
	if err != nil {
		return nil, err
	}
	return ghapi.New(ghapi.Options{
		BaseURL: cfg.BaseURL, HTTP: hc, Tokens: s.tokens, CacheKey: "actions:" + it.ID, MaxWait: s.o.MaxWait, Sleep: s.o.Sleep, Now: s.o.Now,
		Auth: ghapi.Auth{Mode: "app", AppID: cfg.ActionsAppID, InstallationID: cfg.ActionsInstallationID, PrivateKeyPEM: sec.ActionsPrivateKey},
	})
}

// writeClient è il client con cui si scrive (pull request di adozione e di Renovate): la App
// «azioni» se è installata, altrimenti la credenziale dell'integrazione.
func (s *Service) writeClient(it *Integration, sec secrets) (*ghapi.Client, error) {
	if it.Config.ActionsReady() && sec.ActionsPrivateKey != "" {
		return s.actionsClient(it, sec)
	}
	return s.client(it.ID, it.Config, sec)
}

// InstallURL è l'indirizzo per installare (o rivedere) una App creata da Regia.
func InstallURL(c Config, kind string) string {
	slug := c.AppSlug
	if kind == ManifestActions {
		slug = c.ActionsAppSlug
	}
	if slug == "" {
		return ""
	}
	return webBase(c.BaseURL) + "/apps/" + url.PathEscape(slug) + "/installations/new"
}
