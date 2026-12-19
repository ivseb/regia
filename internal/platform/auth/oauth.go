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
	var st OAuthSettings
	err := tx.QueryRow(ctx, "select enabled, registration_enabled, updated_at from oauth_settings").Scan(&st.Enabled, &st.RegistrationEnabled, &st.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return OAuthSettings{Enabled: true, RegistrationEnabled: true}, nil
	}
	return st, err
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
		if err := tx.QueryRow(ctx, `update oauth_settings set enabled = $1, registration_enabled = $2, updated_at = now(), updated_by = $3
			returning enabled, registration_enabled, updated_at`, enabled, registration, p.AccountID).Scan(&st.Enabled, &st.RegistrationEnabled, &st.UpdatedAt); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Event{Action: "oauth.settings", EntityType: "oauth_settings", ActorAccountID: p.AccountID, IP: ip,
			Payload: map[string]any{"enabled": enabled, "registration_enabled": registration}})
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
	if len(in.RedirectURIs) == 0 || len(in.RedirectURIs) > 5 {
		return OAuthClient{}, oauthErr(400, "invalid_redirect_uri", "servono da 1 a 5 redirect_uris")
	}
	uris := []string{}
	for _, u := range in.RedirectURIs {
		if !ValidRedirectURI(u) {
			return OAuthClient{}, oauthErr(400, "invalid_redirect_uri", "redirect_uri non ammesso: solo https oppure http verso 127.0.0.1, [::1] o localhost")
		}
		if !slices.Contains(uris, u) {
			uris = append(uris, u)
		}
	}
	for _, g := range in.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			return OAuthClient{}, oauthErr(400, "invalid_client_metadata", "grant_types ammessi: authorization_code e refresh_token")
		}
	}
	for _, rt := range in.ResponseTypes {
		if rt != "code" {
			return OAuthClient{}, oauthErr(400, "invalid_client_metadata", "response_types ammesso: code")
		}
	}
	if m := in.TokenEndpointAuthMethod; m != "" && m != "none" && m != "client_secret_post" && m != "client_secret_basic" {
		return OAuthClient{}, oauthErr(400, "invalid_client_metadata", "token_endpoint_auth_method ammesso: none")
	}
	if _, err := parseScope(in.Scope); err != nil {
		return OAuthClient{}, oauthErr(400, "invalid_client_metadata", "scope ammessi: mcp:read e mcp:write")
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
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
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
		var n int
		if err := tx.QueryRow(ctx, "select count(*) from oauth_clients where revoked_at is null").Scan(&n); err != nil {
			return err
		}
		if n >= MaxOAuthClients {
			return oauthErr(503, "temporarily_unavailable", "troppi client registrati: riprova più tardi")
		}
		if err := tx.QueryRow(ctx, `insert into oauth_clients (name, client_uri, software_id, software_version, redirect_uris, created_ip)
			values ($1, nullif($2, ''), nullif($3, ''), nullif($4, ''), $5, $6) returning id, created_at`,
			c.Name, c.ClientURI, c.SoftwareID, c.SoftwareVersion, c.RedirectURIs, ipOrNil(ip)).Scan(&c.ID, &c.CreatedAt); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Event{Action: "oauth.client_register", EntityType: "oauth_client", EntityID: c.ID, IP: ip,
			Payload: map[string]any{"redirect_hosts": redirectHosts(c.RedirectURIs), "software_id": c.SoftwareID}})
	})
	return c, err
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

func scanClient(row pgx.Row) (*OAuthClient, error) {
	var c OAuthClient
	var uri, sid, sver *string
	err := row.Scan(&c.ID, &c.Name, &uri, &sid, &sver, &c.RedirectURIs, &c.CreatedAt, &c.LastUsedAt, &c.RevokedAt)
	if err != nil {
		return nil, err
	}
	c.ClientURI, c.SoftwareID, c.SoftwareVersion = sqlval.Deref(uri), sqlval.Deref(sid), sqlval.Deref(sver)
	return &c, nil
}

const clientCols = "id, name, client_uri, software_id, software_version, redirect_uris, created_at, last_used_at, revoked_at"

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// OAuthClientByID legge un client (anche revocato); ErrOAuthNotFound se non c'è.
func (s *Service) OAuthClientByID(ctx context.Context, id string) (*OAuthClient, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrOAuthNotFound
	}
	var c *OAuthClient
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		var err error
		c, err = scanClient(tx.QueryRow(ctx, "select "+clientCols+" from oauth_clients where id = $1", id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrOAuthNotFound
		}
		return err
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
		rows, err := tx.Query(ctx, "select "+clientCols+", coalesce(u.grants, 0) from oauth_clients c left join oauth_client_usage() u on u.client_id = c.id order by c.created_at desc limit 500")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v OAuthClientView
			var uri, sid, sver *string
			if err := rows.Scan(&v.ID, &v.Name, &uri, &sid, &sver, &v.RedirectURIs, &v.CreatedAt, &v.LastUsedAt, &v.RevokedAt, &v.Grants); err != nil {
				return err
			}
			v.ClientURI, v.SoftwareID, v.SoftwareVersion = sqlval.Deref(uri), sqlval.Deref(sid), sqlval.Deref(sver)
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

// RevokeOAuthClient revoca un client: i suoi token smettono di valere subito in tutte le organizzazioni.
func (s *Service) RevokeOAuthClient(ctx context.Context, p *Principal, id string, ip netip.Addr) error {
	if !uuidRe.MatchString(id) {
		return ErrOAuthNotFound
	}
	return s.db.Global(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "update oauth_clients set revoked_at = now(), revoked_by = $2 where id = $1 and revoked_at is null", id, p.AccountID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrOAuthNotFound
		}
		if _, err := tx.Exec(ctx, "delete from oauth_requests where client_id = $1", id); err != nil {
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
		return tx.QueryRow(ctx, `insert into oauth_requests (client_id, redirect_uri, state, code_challenge, scope, resource, created_ip, expires_at)
			values ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8) returning id`,
			in.ClientID, in.RedirectURI, in.State, in.CodeChallenge, in.Scope, in.Resource, ipOrNil(ip), time.Now().Add(OAuthRequestTTL)).Scan(&id)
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
		var p OAuthPending
		var state *string
		var clientID string
		err = tx.QueryRow(ctx, `update oauth_requests set account_id = $2
			where id = $1 and (account_id is null or account_id = $2) and expires_at > now()
			returning id, client_id, redirect_uri, state, scope, resource, expires_at, code_challenge`, id, accountID).
			Scan(&p.ID, &clientID, &p.RedirectURI, &state, &p.Scope, &p.Resource, &p.ExpiresAt, &p.CodeChallenge)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrOAuthNotFound
		}
		if err != nil {
			return err
		}
		c, err := scanClient(tx.QueryRow(ctx, "select "+clientCols+" from oauth_clients where id = $1 and revoked_at is null", clientID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrOAuthNotFound
		}
		if err != nil {
			return err
		}
		p.Client, p.State = *c, sqlval.Deref(state)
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
	err = tx.QueryRow(ctx, `select coalesce((select mcp_enabled from ai_settings where tenant_id = app_tenant()), false),
		coalesce((select enabled from mcp_oauth_settings where tenant_id = app_tenant()), true)`).Scan(&mcpOn, &oauthOn)
	return
}

// memberPermissions sono i permessi a livello di tenant del membro (come loadTenant).
func memberPermissions(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	var supplier bool
	if err := tx.QueryRow(ctx, "select coalesce((select member_type = 'supplier' from members where id = $1::uuid), false)", memberID).Scan(&supplier); err != nil {
		return nil, err
	}
	if supplier {
		return nil, nil // un fornitore non ha permessi dell'organizzazione (loadTenant)
	}
	rows, err := tx.Query(ctx, `
		select distinct unnest(r.permissions)
		from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null
		  and assignment_active(ra.valid_from, ra.expires_at)
		  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, $1)`, memberID)
	if err != nil {
		return nil, err
	}
	perms, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	extra, err := areaOwnerPermissions(ctx, tx, memberID)
	if err != nil {
		return nil, err
	}
	rules, err := rbac.Governance(ctx, tx)
	return rules.Permissions(append(perms, extra...)), err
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
			perms, err := memberPermissions(ctx, tx, m.MemberID)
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
	if err := s.db.Global(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "delete from oauth_requests where id = $1 and account_id = $2 and expires_at > now()", req.ID, p.AccountID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrOAuthNotFound
		}
		if d.Approve {
			_, err = tx.Exec(ctx, "update oauth_clients set last_used_at = now() where id = $1", req.Client.ID)
		}
		return err
	}); err != nil {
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
		var grantID string
		err := tx.QueryRow(ctx, `update oauth_grants set read_only = $3, resource = $4
			where member_id = $1 and client_id = $2 and revoked_at is null and expires_at > now() returning id`,
			m.MemberID, req.Client.ID, d.ReadOnly, req.Resource).Scan(&grantID)
		if errors.Is(err, pgx.ErrNoRows) {
			// Un consenso scaduto ma non revocato lascia il posto al nuovo.
			if _, err := tx.Exec(ctx, `update oauth_grants set revoked_at = now(), revoked_reason = 'expired'
				where member_id = $1 and client_id = $2 and revoked_at is null`, m.MemberID, req.Client.ID); err != nil {
				return err
			}
			var n int
			if err := tx.QueryRow(ctx, "select count(*) from oauth_grants where member_id = $1 and revoked_at is null and expires_at > now()", m.MemberID).Scan(&n); err != nil {
				return err
			}
			if n >= maxOAuthGrants {
				return oauthErr(409, "too_many_grants", "hai già 50 app collegate: scollegane qualcuna dal profilo")
			}
			err = tx.QueryRow(ctx, `insert into oauth_grants (tenant_id, member_id, client_id, read_only, resource, expires_at)
				values ($1, $2, $3, $4, $5, $6) returning id`, m.TenantID, m.MemberID, req.Client.ID, d.ReadOnly, req.Resource, time.Now().Add(OAuthGrantTTL)).Scan(&grantID)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into oauth_tokens (tenant_id, grant_id, kind, token_hash, redirect_uri, code_challenge, expires_at)
			values ($1, $2, 'code', $3, $4, $5, $6)`, m.TenantID, grantID, codeHash, req.RedirectURI, req.CodeChallenge, time.Now().Add(OAuthCodeTTL)); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Event{Action: "oauth.consent", EntityType: "oauth_grant", EntityID: grantID,
			ActorAccountID: p.AccountID, ActorMemberID: m.MemberID, IP: ip,
			Payload: map[string]any{"client_id": req.Client.ID, "read_only": d.ReadOnly, "redirect_host": redirectHosts([]string{req.RedirectURI})}})
	})
	if err != nil {
		return nil, err
	}
	out.Code = code
	return out, nil
}
