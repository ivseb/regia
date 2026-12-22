package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/auth/internal/authsql"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Autorizzazione OAuth 2.1 del server MCP (migrazione 0161, docs/development/ai.md «OAuth del
// server MCP»). Regia è l'authorization server della propria risorsa protetta, il server MCP:
//   - client pubblici registrati in modo dinamico (RFC 7591), con redirect_uri https o di
//     loopback (http://127.0.0.1|localhost|[::1]:<porta>), confrontato in modo esatto;
//   - codice di autorizzazione monouso (due minuti) con PKCE S256 obbligatorio;
//   - access token di un'ora legato alla risorsa (RFC 8707), refresh token di 30 giorni che
//     ruota a ogni uso: un refresh token o un codice usati due volte revocano il consenso;
//   - il consenso («grant») è di una persona in un'organizzazione, con la sola lettura o anche
//     gli strumenti di proposta: il token vale come un token personale con gli stessi permessi;
//   - dei token si conserva solo lo sha256; si possono spegnere la registrazione o tutto l'OAuth
//     per l'istanza (superamministratore) e l'OAuth per un'organizzazione (chi la amministra).

const (
	// Prefissi dei segreti: il middleware riconosce l'access token OAuth dal prefisso.
	OAuthAccessPrefix  = "myo_"
	OAuthRefreshPrefix = "myr_"
	oauthCodePrefix    = "myc_"

	OAuthAccessTTL  = time.Hour
	OAuthRefreshTTL = 30 * 24 * time.Hour
	OAuthGrantTTL   = 365 * 24 * time.Hour
	OAuthCodeTTL    = 2 * time.Minute
	OAuthRequestTTL = 10 * time.Minute

	// MaxOAuthClients è il numero massimo di client registrati e non revocati nell'istanza.
	MaxOAuthClients = 500
	// maxOAuthGrants: app collegate attive per membro.
	maxOAuthGrants = 50

	ScopeRead  = "mcp:read"
	ScopeWrite = "mcp:write"
)

// OAuthScopes sono gli scope offerti dalla risorsa MCP.
var OAuthScopes = []string{ScopeRead, ScopeWrite}

// OAuthError è un errore del protocollo (RFC 6749 §5.2, RFC 7591 §3.2.2): codice e descrizione.
type OAuthError struct {
	Status int
	Code   string
	Desc   string
}

func (e *OAuthError) Error() string { return e.Code + ": " + e.Desc }

func oauthErr(status int, code, desc string) *OAuthError {
	return &OAuthError{Status: status, Code: code, Desc: desc}
}

var (
	// ErrOAuthOff: l'OAuth del server MCP è spento nell'istanza.
	ErrOAuthOff = errors.New("il collegamento con OAuth è spento in questa istanza")
	// ErrOAuthNotFound: richiesta, client o consenso inesistenti (o di un altro account).
	ErrOAuthNotFound = errors.New("non trovato")
	// ErrOAuthTenantUnavailable: nell'organizzazione scelta il server MCP o l'OAuth sono spenti.
	ErrOAuthTenantUnavailable = errors.New("in questa organizzazione il collegamento delle app non è disponibile")
)

// OAuthSettings sono le impostazioni dell'istanza.
type OAuthSettings struct {
	Enabled             bool      `json:"enabled"`
	RegistrationEnabled bool      `json:"registration_enabled"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// OAuthClient è un client registrato.
type OAuthClient struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	ClientURI       string     `json:"client_uri"`
	SoftwareID      string     `json:"software_id"`
	SoftwareVersion string     `json:"software_version"`
	RedirectURIs    []string   `json:"redirect_uris"`
	CreatedAt       time.Time  `json:"created_at"`
	LastUsedAt      *time.Time `json:"last_used_at"`
	RevokedAt       *time.Time `json:"revoked_at"`
}

// OAuthClientInput sono i metadati della registrazione (RFC 7591 §2), già letti dal JSON.
type OAuthClientInput struct {
	Name, ClientURI, SoftwareID, SoftwareVersion string
	RedirectURIs                                 []string
	GrantTypes, ResponseTypes                    []string
	TokenEndpointAuthMethod                      string
	Scope                                        string
}

func randomSecret(prefix string) (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	s := prefix + base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(s))
	return s, h[:], nil
}

func hashSecret(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

// ---------------------------------------------------------------------
// Impostazioni dell'istanza
// ---------------------------------------------------------------------

func oauthSettings(ctx context.Context, tx pgx.Tx) (OAuthSettings, error) {
	row, err := authsql.New(tx).OAuthSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return OAuthSettings{Enabled: true, RegistrationEnabled: true}, nil
	}
	return OAuthSettings(row), err
}

// OAuthSettings legge le impostazioni dell'istanza.
func (s *Service) OAuthSettings(ctx context.Context) (OAuthSettings, error) {
	var st OAuthSettings
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		var err error
		st, err = oauthSettings(ctx, tx)
		return err
	})
	return st, err
}

// SetOAuthSettings cambia le impostazioni dell'istanza (solo il superamministratore, da una sessione).
func (s *Service) SetOAuthSettings(ctx context.Context, p *Principal, enabled, registration bool, ip netip.Addr) (OAuthSettings, error) {
	var st OAuthSettings
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		row, err := authsql.New(tx).UpdateOAuthSettings(ctx, authsql.UpdateOAuthSettingsParams{Enabled: enabled, RegistrationEnabled: registration, AccountID: p.AccountID})
		if err != nil {
			return err
		}
		st = OAuthSettings(row)
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "oauth.settings", EntityType: "oauth_settings", ActorAccountID: p.AccountID, IP: ip},
			oauthSettingsPayload{Enabled: enabled, RegistrationEnabled: registration})
	})
	return st, err
}

// ---------------------------------------------------------------------
// Registrazione dinamica dei client (RFC 7591)
// ---------------------------------------------------------------------

// ValidRedirectURI dice se un redirect_uri si può registrare: https con un host, oppure http
// verso il loopback (127.0.0.1, [::1], localhost) per i client nativi (RFC 8252 §7.3). Niente
// frammenti, credenziali, schemi personalizzati né caratteri jolly.
func ValidRedirectURI(raw string) bool {
	if raw == "" || len(raw) > 2000 || strings.ContainsAny(raw, " \t\r\n\\*") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Fragment != "" || strings.Contains(raw, "#") || u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return u.Hostname() != ""
	case "http":
		return loopbackHost(u.Hostname())
	}
	return false
}

func loopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// cleanText toglie i caratteri di controllo e taglia a n caratteri.
func cleanText(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '​' || r == '‮' || r == '‭' {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
	}
	return strings.TrimSpace(s)
}

// RegisterOAuthClient registra un client pubblico. Gli errori sono *OAuthError (invalid_redirect_uri,
// invalid_client_metadata) o ErrOAuthOff; la registrazione spenta è un *OAuthError 403.
func (s *Service) RegisterOAuthClient(ctx context.Context, in OAuthClientInput, ip netip.Addr) (OAuthClient, error) {
	uris, err := validateClientMetadata(in)
	if err != nil {
		return OAuthClient{}, err
	}
	c := OAuthClient{Name: cleanText(in.Name, 100), SoftwareID: cleanText(in.SoftwareID, 100), SoftwareVersion: cleanText(in.SoftwareVersion, 40), RedirectURIs: uris}
	if c.Name == "" {
		c.Name = "Client MCP senza nome"
	}
	if cu := strings.TrimSpace(in.ClientURI); cu != "" {
		if u, err := url.Parse(cu); err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && len(cu) <= 500 {
			c.ClientURI = cu
		}
	}
	err = s.db.Global(ctx, func(tx pgx.Tx) error {
		return insertOAuthClient(ctx, tx, &c, ip)
	})
	return c, err
}

// validateClientMetadata controlla i metadati della registrazione e restituisce i redirect_uri senza doppioni.
func validateClientMetadata(in OAuthClientInput) ([]string, error) {
	if len(in.RedirectURIs) == 0 || len(in.RedirectURIs) > 5 {
		return nil, oauthErr(400, "invalid_redirect_uri", "servono da 1 a 5 redirect_uris")
	}
	uris := []string{}
	for _, u := range in.RedirectURIs {
		if !ValidRedirectURI(u) {
			return nil, oauthErr(400, "invalid_redirect_uri", "redirect_uri non ammesso: solo https oppure http verso 127.0.0.1, [::1] o localhost")
		}
		if !slices.Contains(uris, u) {
			uris = append(uris, u)
		}
	}
	for _, g := range in.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			return nil, oauthErr(400, "invalid_client_metadata", "grant_types ammessi: authorization_code e refresh_token")
		}
	}
	for _, rt := range in.ResponseTypes {
		if rt != "code" {
			return nil, oauthErr(400, "invalid_client_metadata", "response_types ammesso: code")
		}
	}
	if m := in.TokenEndpointAuthMethod; m != "" && m != "none" && m != "client_secret_post" && m != "client_secret_basic" {
		return nil, oauthErr(400, "invalid_client_metadata", "token_endpoint_auth_method ammesso: none")
	}
	if _, err := parseScope(in.Scope); err != nil {
		return nil, oauthErr(400, "invalid_client_metadata", "scope ammessi: mcp:read e mcp:write")
	}
	return uris, nil
}

// insertOAuthClient scrive il client se la registrazione è accesa e c'è posto, e ne traccia la creazione.
func insertOAuthClient(ctx context.Context, tx pgx.Tx, c *OAuthClient, ip netip.Addr) error {
	st, err := oauthSettings(ctx, tx)
	if err != nil {
		return err
	}
	if !st.Enabled {
		return ErrOAuthOff
	}
	if !st.RegistrationEnabled {
		return oauthErr(403, "access_denied", "la registrazione dinamica dei client è spenta in questa istanza")
	}
	q := authsql.New(tx)
	n, err := q.CountActiveOAuthClients(ctx)
	if err != nil {
		return err
	}
	if n >= MaxOAuthClients {
		return oauthErr(503, "temporarily_unavailable", "troppi client registrati: riprova più tardi")
	}
	created, err := q.InsertOAuthClient(ctx, authsql.InsertOAuthClientParams{Name: c.Name, ClientUri: c.ClientURI, SoftwareID: c.SoftwareID,
		SoftwareVersion: c.SoftwareVersion, RedirectUris: c.RedirectURIs, CreatedIp: ipOrNil(ip)})
	if err != nil {
		return err
	}
	c.ID, c.CreatedAt = created.ID, created.CreatedAt
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "oauth.client_register", EntityType: "oauth_client", EntityID: c.ID, IP: ip},
		oauthClientRegisterPayload{RedirectHosts: redirectHosts(c.RedirectURIs), SoftwareID: c.SoftwareID})
}

func redirectHosts(uris []string) []string {
	out := []string{}
	for _, u := range uris {
		if p, err := url.Parse(u); err == nil && !slices.Contains(out, p.Host) {
			out = append(out, p.Host)
		}
	}
	return out
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// OAuthClientByID legge un client (anche revocato); ErrOAuthNotFound se non c'è.
func (s *Service) OAuthClientByID(ctx context.Context, id string) (*OAuthClient, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrOAuthNotFound
	}
	var c *OAuthClient
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		row, err := authsql.New(tx).OAuthClientByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrOAuthNotFound
		}
		if err != nil {
			return err
		}
		c = &OAuthClient{ID: row.ID, Name: row.Name, ClientURI: row.ClientUri, SoftwareID: row.SoftwareID, SoftwareVersion: row.SoftwareVersion,
			RedirectURIs: row.RedirectUris, CreatedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt, RevokedAt: row.RevokedAt}
		return nil
	})
	return c, err
}

// OAuthClientView è un client nell'elenco del superamministratore, con i consensi attivi.
type OAuthClientView struct {
	OAuthClient
	Grants int `json:"grants"`
}

// ListOAuthClients elenca i client dell'istanza, i più recenti prima.
func (s *Service) ListOAuthClients(ctx context.Context) ([]OAuthClientView, error) {
	out := []OAuthClientView{}
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		rows, err := authsql.New(tx).ListOAuthClients(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, OAuthClientView{Grants: int(r.Grants), OAuthClient: OAuthClient{ID: r.ID, Name: r.Name, ClientURI: r.ClientUri,
				SoftwareID: r.SoftwareID, SoftwareVersion: r.SoftwareVersion, RedirectURIs: r.RedirectUris, CreatedAt: r.CreatedAt,
				LastUsedAt: r.LastUsedAt, RevokedAt: r.RevokedAt}})
		}
		return nil
	})
	return out, err
}

// RevokeOAuthClient revoca un client: i suoi token smettono di valere subito in tutte le organizzazioni.
func (s *Service) RevokeOAuthClient(ctx context.Context, p *Principal, id string, ip netip.Addr) error {
	if !uuidRe.MatchString(id) {
		return ErrOAuthNotFound
	}
	return s.db.Global(ctx, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		n, err := q.RevokeOAuthClient(ctx, authsql.RevokeOAuthClientParams{ID: id, AccountID: p.AccountID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrOAuthNotFound
		}
		if err := q.DeleteClientRequests(ctx, id); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Event{Action: "oauth.client_revoke", EntityType: "oauth_client", EntityID: id, ActorAccountID: p.AccountID, IP: ip})
	})
}

// ---------------------------------------------------------------------
// Richiesta di autorizzazione e consenso
// ---------------------------------------------------------------------

// parseScope legge lo scope richiesto: mcp:read, mcp:write; offline_access si ignora (il refresh
// token c'è sempre). Restituisce se è chiesta la scrittura (vuoto = la persona sceglie).
func parseScope(scope string) (write bool, err error) {
	for _, sc := range strings.Fields(scope) {
		switch sc {
		case ScopeRead, "offline_access":
		case ScopeWrite:
			write = true
		default:
			return false, oauthErr(400, "invalid_scope", "scope sconosciuto: "+sc)
		}
	}
	return write, nil
}

// ValidOAuthScope controlla lo scope di una richiesta di autorizzazione.
func ValidOAuthScope(scope string) bool {
	_, err := parseScope(scope)
	return err == nil
}

// OAuthAuthorizeInput è una richiesta di autorizzazione già controllata dall'API (client,
// redirect_uri esatto, PKCE, risorsa canonica).
type OAuthAuthorizeInput struct {
	ClientID, RedirectURI, State, CodeChallenge, Scope, Resource string
}

// NewOAuthRequest salva la richiesta in attesa del consenso e ne restituisce l'identificativo.
func (s *Service) NewOAuthRequest(ctx context.Context, in OAuthAuthorizeInput, ip netip.Addr) (string, error) {
	var id string
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		var err error
		id, err = authsql.New(tx).InsertOAuthRequest(ctx, authsql.InsertOAuthRequestParams{ClientID: in.ClientID, RedirectUri: in.RedirectURI,
			State: in.State, CodeChallenge: in.CodeChallenge, Scope: in.Scope, Resource: in.Resource, CreatedIp: ipOrNil(ip),
			ExpiresAt: time.Now().Add(OAuthRequestTTL)})
		return err
	})
	return id, err
}

// OAuthPending è una richiesta in attesa del consenso, come la vede la persona.
type OAuthPending struct {
	ID          string
	Client      OAuthClient
	RedirectURI string
	State       string
	Scope       string
	Resource    string
	ExpiresAt   time.Time
	// CodeChallenge è la sfida PKCE S256 (non si mostra).
	CodeChallenge string
	// WriteRequested: il client ha chiesto mcp:write; ReadOnlyRequested: ha chiesto solo mcp:read.
	WriteRequested    bool
	ReadOnlyRequested bool
}

// OAuthRequest legge una richiesta in attesa e la lega all'account che la apre per primo: un
// altro account non la vede. ErrOAuthNotFound se non c'è, è scaduta o il client è revocato.
func (s *Service) OAuthRequest(ctx context.Context, id, accountID string) (*OAuthPending, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrOAuthNotFound
	}
	var out *OAuthPending
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		st, err := oauthSettings(ctx, tx)
		if err != nil {
			return err
		}
		if !st.Enabled {
			return ErrOAuthOff
		}
		q := authsql.New(tx)
		req, err := q.BindOAuthRequest(ctx, authsql.BindOAuthRequestParams{ID: id, AccountID: accountID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrOAuthNotFound
		}
		if err != nil {
			return err
		}
		p := OAuthPending{ID: req.ID, RedirectURI: req.RedirectUri, Scope: req.Scope, Resource: req.Resource, ExpiresAt: req.ExpiresAt,
			CodeChallenge: req.CodeChallenge, State: sqlval.Deref(req.State)}
		row, err := q.ActiveOAuthClientByID(ctx, req.ClientID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrOAuthNotFound
		}
		if err != nil {
			return err
		}
		p.Client = OAuthClient{ID: row.ID, Name: row.Name, ClientURI: row.ClientUri, SoftwareID: row.SoftwareID, SoftwareVersion: row.SoftwareVersion,
			RedirectURIs: row.RedirectUris, CreatedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt, RevokedAt: row.RevokedAt}
		p.WriteRequested, _ = parseScope(p.Scope)
		p.ReadOnlyRequested = !p.WriteRequested && slices.Contains(strings.Fields(p.Scope), ScopeRead)
		out = &p
		return nil
	})
	return out, err
}

// OAuthTenantChoice è un'organizzazione della persona nella pagina del consenso.
type OAuthTenantChoice struct {
	TenantID string `json:"tenant_id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	// Available: si può collegare (organizzazione attiva, server MCP e OAuth accesi).
	Available bool `json:"available"`
	// Reason, se non disponibile: suspended, mcp_off, oauth_off.
	Reason string `json:"reason,omitempty"`
	// CanWrite: la persona ha almeno un permesso che non è di sola lettura.
	CanWrite bool `json:"can_write"`
}

// tenantOAuthOpen dice se nel tenant della transazione il server MCP e l'OAuth sono accesi.
func tenantOAuthOpen(ctx context.Context, tx pgx.Tx) (mcpOn, oauthOn bool, err error) {
	row, err := authsql.New(tx).TenantOAuthOpen(ctx)
	return row.McpOn, row.OauthOn, err
}

func hasWrite(perms []string) bool {
	for _, p := range perms {
		if !strings.HasSuffix(p, ".read") {
			return true
		}
	}
	return false
}

// readOnlyPermissions riduce i permessi a quelli di lettura («*» vale tutti i permessi noti).
func readOnlyPermissions(perms []string) []string {
	if rbac.Has(perms, rbac.All) {
		perms = rbac.Known
	}
	out := []string{}
	for _, p := range perms {
		if strings.HasSuffix(p, ".read") && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// OAuthTenantChoices sono le organizzazioni della persona con la loro disponibilità.
func (s *Service) OAuthTenantChoices(ctx context.Context, p *Principal) ([]OAuthTenantChoice, error) {
	out := []OAuthTenantChoice{}
	for _, m := range p.Tenants {
		c := OAuthTenantChoice{TenantID: m.TenantID, Slug: m.Slug, Name: m.Name}
		if !m.Active() {
			c.Reason = "suspended"
			out = append(out, c)
			continue
		}
		err := s.db.InTenant(ctx, m.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
			mcpOn, oauthOn, err := tenantOAuthOpen(ctx, tx)
			if err != nil {
				return err
			}
			switch {
			case !mcpOn:
				c.Reason = "mcp_off"
			case !oauthOn:
				c.Reason = "oauth_off"
			default:
				c.Available = true
			}
			perms, err := PermissionsOf(ctx, tx, m.MemberID)
			c.CanWrite = hasWrite(perms)
			return err
		})
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// OAuthDecision è la scelta della persona nella pagina del consenso.
type OAuthDecision struct {
	Approve  bool
	TenantID string
	ReadOnly bool
}

// OAuthRedirect è dove tornare al client: codice o errore, con lo state della richiesta.
type OAuthRedirect struct {
	RedirectURI string
	Code        string
	Error       string
	State       string
}

// DecideOAuthRequest applica la scelta della persona (sessione con cookie): con il sì crea o
// aggiorna il consenso nell'organizzazione scelta ed emette un codice monouso; con il no
// restituisce access_denied. La richiesta si consuma in entrambi i casi.
func (s *Service) DecideOAuthRequest(ctx context.Context, p *Principal, id string, d OAuthDecision, ip netip.Addr) (*OAuthRedirect, error) {
	req, err := s.OAuthRequest(ctx, id, p.AccountID)
	if err != nil {
		return nil, err
	}
	var m *Membership
	if d.Approve {
		for i := range p.Tenants {
			if p.Tenants[i].TenantID == d.TenantID && p.Tenants[i].Active() {
				m = &p.Tenants[i]
			}
		}
		if m == nil {
			return nil, ErrOAuthTenantUnavailable
		}
		if req.ReadOnlyRequested {
			d.ReadOnly = true // la persona non può dare più di quanto chiede il client
		}
		if err := s.db.InTenant(ctx, m.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
			mcpOn, oauthOn, err := tenantOAuthOpen(ctx, tx)
			if err != nil {
				return err
			}
			if !mcpOn || !oauthOn {
				return ErrOAuthTenantUnavailable
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	// La richiesta vale una volta sola: si consuma prima di emettere il codice.
	if err := s.consumeOAuthRequest(ctx, req, p.AccountID, d.Approve); err != nil {
		return nil, err
	}
	out := &OAuthRedirect{RedirectURI: req.RedirectURI, State: req.State}
	if !d.Approve {
		out.Error = "access_denied"
		return out, nil
	}
	code, codeHash, err := randomSecret(oauthCodePrefix)
	if err != nil {
		return nil, err
	}
	err = s.db.InTenant(ctx, m.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		grantID, err := upsertOAuthGrant(ctx, q, m, req, d.ReadOnly)
		if err != nil {
			return err
		}
		if err := q.InsertOAuthCode(ctx, authsql.InsertOAuthCodeParams{TenantID: m.TenantID, GrantID: grantID, TokenHash: codeHash,
			RedirectUri: req.RedirectURI, CodeChallenge: req.CodeChallenge, ExpiresAt: time.Now().Add(OAuthCodeTTL)}); err != nil {
			return err
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "oauth.consent", EntityType: "oauth_grant", EntityID: grantID,
			ActorAccountID: p.AccountID, ActorMemberID: m.MemberID, IP: ip},
			oauthConsentPayload{ClientID: req.Client.ID, ReadOnly: d.ReadOnly, RedirectHost: redirectHosts([]string{req.RedirectURI})})
	})
	if err != nil {
		return nil, err
	}
	out.Code = code
	return out, nil
}

// consumeOAuthRequest cancella la richiesta in attesa e, se approvata, segna l'uso del client.
func (s *Service) consumeOAuthRequest(ctx context.Context, req *OAuthPending, accountID string, approve bool) error {
	return s.db.Global(ctx, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		n, err := q.ConsumeOAuthRequest(ctx, authsql.ConsumeOAuthRequestParams{ID: req.ID, AccountID: accountID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrOAuthNotFound
		}
		if approve {
			return q.TouchOAuthClient(ctx, req.Client.ID)
		}
		return nil
	})
}

// upsertOAuthGrant aggiorna il consenso vivo della persona per il client o ne crea uno nuovo.
func upsertOAuthGrant(ctx context.Context, q *authsql.Queries, m *Membership, req *OAuthPending, readOnly bool) (string, error) {
	grantID, err := q.UpdateOAuthGrant(ctx, authsql.UpdateOAuthGrantParams{ReadOnly: readOnly, Resource: req.Resource, MemberID: m.MemberID, ClientID: req.Client.ID})
	if !errors.Is(err, pgx.ErrNoRows) {
		return grantID, err
	}
	// Un consenso scaduto ma non revocato lascia il posto al nuovo.
	if err := q.ExpireOAuthGrants(ctx, authsql.ExpireOAuthGrantsParams{MemberID: m.MemberID, ClientID: req.Client.ID}); err != nil {
		return "", err
	}
	n, err := q.CountLiveOAuthGrants(ctx, m.MemberID)
	if err != nil {
		return "", err
	}
	if n >= maxOAuthGrants {
		return "", oauthErr(409, "too_many_grants", "hai già 50 app collegate: scollegane qualcuna dal profilo")
	}
	return q.InsertOAuthGrant(ctx, authsql.InsertOAuthGrantParams{TenantID: m.TenantID, MemberID: m.MemberID, ClientID: req.Client.ID,
		ReadOnly: readOnly, Resource: req.Resource, ExpiresAt: time.Now().Add(OAuthGrantTTL)})
}
