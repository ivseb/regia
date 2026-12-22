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
	OAuthAccessPrefix = "myo_"
	// OAuthRefreshPrefix distingue i refresh token OAuth dagli altri segreti.
	OAuthRefreshPrefix = "myr_"
	oauthCodePrefix    = "myc_"

	// OAuthAccessTTL è la validità di un access token OAuth.
	OAuthAccessTTL = time.Hour
	// OAuthRefreshTTL è la validità di un refresh token OAuth.
	OAuthRefreshTTL = 30 * 24 * time.Hour
	// OAuthGrantTTL è la durata del consenso dato a un'app collegata: dopo un anno va riconfermato.
	OAuthGrantTTL = 365 * 24 * time.Hour
	// OAuthCodeTTL è la validità del codice di autorizzazione, da scambiare subito con i token.
	OAuthCodeTTL = 2 * time.Minute
	// OAuthRequestTTL è il tempo che la persona ha, dopo aver aperto la richiesta di autorizzazione, per approvarla.
	OAuthRequestTTL = 10 * time.Minute

	// MaxOAuthClients è il numero massimo di client registrati e non revocati nell'istanza.
	MaxOAuthClients = 500
	// maxOAuthGrants: app collegate attive per membro.
	maxOAuthGrants = 50

	// ScopeRead è lo scope che consente la sola lettura alla risorsa MCP.
	ScopeRead = "mcp:read"
	// ScopeWrite è lo scope che consente anche la scrittura alla risorsa MCP.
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

// Error rende l'errore nella forma «codice: descrizione» del protocollo; stato HTTP e campi servono alla risposta.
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
