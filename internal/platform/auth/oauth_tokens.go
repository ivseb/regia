package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Token OAuth del server MCP (oauth.go): scambio del codice, rinnovo con rotazione, revoca
// (RFC 7009), autenticazione delle richieste MCP, «App collegate» della persona e
// dell'organizzazione, interruttore dell'organizzazione.

// OAuthTokens è la risposta dell'endpoint token (RFC 6749 §5.1).
type OAuthTokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	Scope        string
}

var verifierRe = regexp.MustCompile(`^[A-Za-z0-9\-._~]{43,128}$`)

// ValidCodeChallenge: una sfida S256 è l'hash in base64url senza padding (43 caratteri).
func ValidCodeChallenge(c string) bool {
	return len(c) == 43 && verifierRe.MatchString(c)
}

func pkceOK(verifier, challenge string) bool {
	if !verifierRe.MatchString(verifier) {
		return false
	}
	h := sha256.Sum256([]byte(verifier))
	got := base64.RawURLEncoding.EncodeToString(h[:])
	return subtle.ConstantTimeCompare([]byte(got), []byte(challenge)) == 1
}

func grantScope(readOnly bool) string {
	if readOnly {
		return ScopeRead
	}
	return ScopeRead + " " + ScopeWrite
}

var errInvalidGrant = oauthErr(400, "invalid_grant", "codice o refresh token non validi, scaduti o già usati")

// tokenTenant trova il tenant di un'impronta (funzione dedicata: avviene prima di sapere il tenant).
func (s *Service) tokenTenant(ctx context.Context, h []byte) (string, error) {
	var tenant *string
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "select oauth_token_tenant($1)::text", h).Scan(&tenant)
	})
	if err != nil {
		return "", err
	}
	return sqlval.Deref(tenant), nil
}

// oauthGrantRow è un consenso con il suo client, letto nel tenant per emettere token.
type oauthGrantRow struct {
	ID, MemberID, ClientID, Resource string
	ReadOnly                         bool
	Usable                           bool // consenso valido, client non revocato, membro e organizzazione attivi, OAuth acceso
}

func loadGrant(ctx context.Context, tx pgx.Tx, grantID string) (*oauthGrantRow, error) {
	var g oauthGrantRow
	err := tx.QueryRow(ctx, `select g.id, g.member_id, g.client_id, g.resource, g.read_only,
			g.revoked_at is null and g.expires_at > now() and c.revoked_at is null
			and m.status = 'active' and m.account_id is not null and (m.access_until is null or m.access_until > now())
			and t.status = 'active' and (select enabled from oauth_settings)
			and coalesce((select enabled from mcp_oauth_settings where tenant_id = app_tenant()), true)
		from oauth_grants g
		join oauth_clients c on c.id = g.client_id
		join members m on m.tenant_id = g.tenant_id and m.id = g.member_id
		join tenants t on t.id = g.tenant_id
		where g.id = $1`, grantID).Scan(&g.ID, &g.MemberID, &g.ClientID, &g.Resource, &g.ReadOnly, &g.Usable)
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// issueTokens emette una coppia access + refresh per il consenso.
func issueTokens(ctx context.Context, tx pgx.Tx, tenantID string, g *oauthGrantRow) (*OAuthTokens, error) {
	access, ah, err := randomSecret(OAuthAccessPrefix)
	if err != nil {
		return nil, err
	}
	refresh, rh, err := randomSecret(OAuthRefreshPrefix)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if _, err := tx.Exec(ctx, `insert into oauth_tokens (tenant_id, grant_id, kind, token_hash, expires_at)
		values ($1, $2, 'access', $3, $4), ($1, $2, 'refresh', $5, $6)`,
		tenantID, g.ID, ah, now.Add(OAuthAccessTTL), rh, now.Add(OAuthRefreshTTL)); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "update oauth_grants set last_used_at = now() where id = $1", g.ID); err != nil {
		return nil, err
	}
	return &OAuthTokens{AccessToken: access, RefreshToken: refresh, ExpiresIn: int(OAuthAccessTTL.Seconds()), Scope: grantScope(g.ReadOnly)}, nil
}

// revokeGrant revoca un consenso e cancella i suoi token (nel tenant della transazione).
func revokeGrant(ctx context.Context, tx pgx.Tx, grantID, reason string) (bool, error) {
	tag, err := tx.Exec(ctx, "update oauth_grants set revoked_at = now(), revoked_reason = $2 where id = $1 and revoked_at is null", grantID, reason)
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, "delete from oauth_tokens where grant_id = $1", grantID); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// OAuthCodeExchange è la richiesta grant_type=authorization_code.
type OAuthCodeExchange struct {
	ClientID, Code, RedirectURI, Verifier string
	// Resource: la risorsa chiesta, già resa canonica dall'API (vuota = quella del consenso).
	Resource string
	IP       netip.Addr
}

// ExchangeOAuthCode scambia il codice con i token. Un codice usato due volte revoca il consenso
// (RFC 6749 §4.1.2). Gli errori di protocollo sono *OAuthError.
func (s *Service) ExchangeOAuthCode(ctx context.Context, in OAuthCodeExchange) (*OAuthTokens, error) {
	if !strings.HasPrefix(in.Code, oauthCodePrefix) || len(in.Code) > 128 {
		return nil, errInvalidGrant
	}
	h := hashSecret(in.Code)
	tenantID, err := s.tokenTenant(ctx, h)
	if err != nil {
		return nil, err
	}
	if tenantID == "" {
		return nil, errInvalidGrant
	}
	var out *OAuthTokens
	var reused bool
	err = s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var grantID, redirectURI, challenge string
		var expires time.Time
		var used *time.Time
		err := tx.QueryRow(ctx, `select grant_id, redirect_uri, code_challenge, expires_at, used_at from oauth_tokens
			where token_hash = $1 and kind = 'code' for update`, h).Scan(&grantID, &redirectURI, &challenge, &expires, &used)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvalidGrant
		}
		if err != nil {
			return err
		}
		g, err := loadGrant(ctx, tx, grantID)
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare([]byte(g.ClientID), []byte(in.ClientID)) != 1 {
			return oauthErr(400, "invalid_grant", "il codice non è stato emesso per questo client")
		}
		if used != nil {
			// Codice riusato: forse rubato. Si revoca il consenso con tutti i suoi token.
			reused = true
			if _, err := revokeGrant(ctx, tx, grantID, "code_reuse"); err != nil {
				return err
			}
			return audit.Append(ctx, tx, audit.Event{Action: "oauth.code_reuse", EntityType: "oauth_grant", EntityID: grantID, ActorMemberID: g.MemberID, IP: in.IP,
				Payload: map[string]any{"client_id": g.ClientID}})
		}
		if time.Now().After(expires) {
			return oauthErr(400, "invalid_grant", "codice scaduto: ripeti l'autorizzazione")
		}
		if in.RedirectURI != redirectURI {
			return oauthErr(400, "invalid_grant", "redirect_uri diverso da quello della richiesta di autorizzazione")
		}
		if !pkceOK(in.Verifier, challenge) {
			return oauthErr(400, "invalid_grant", "code_verifier non corrisponde alla sfida PKCE")
		}
		if in.Resource != "" && in.Resource != g.Resource {
			return oauthErr(400, "invalid_target", "la risorsa non è quella autorizzata")
		}
		if !g.Usable {
			return errInvalidGrant
		}
		if _, err := tx.Exec(ctx, "update oauth_tokens set used_at = now() where token_hash = $1", h); err != nil {
			return err
		}
		out, err = issueTokens(ctx, tx, tenantID, g)
		if err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Event{Action: "oauth.token_issue", EntityType: "oauth_grant", EntityID: grantID, ActorMemberID: g.MemberID, IP: in.IP,
			Payload: map[string]any{"client_id": g.ClientID, "read_only": g.ReadOnly}})
	})
	if reused && err == nil {
		return nil, oauthErr(400, "invalid_grant", "codice già usato: il collegamento è stato revocato")
	}
	if err != nil {
		return nil, err
	}
	s.touchClient(ctx, in.ClientID)
	return out, nil
}

func (s *Service) touchClient(ctx context.Context, clientID string) {
	_ = s.db.Global(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "update oauth_clients set last_used_at = now() where id = $1 and (last_used_at is null or last_used_at < now() - interval '1 hour')", clientID)
		return err
	})
}

// OAuthRefreshInput è la richiesta grant_type=refresh_token.
type OAuthRefreshInput struct {
	ClientID, RefreshToken, Resource, Scope string
	IP                                      netip.Addr
}

// RefreshOAuth ruota il refresh token: il vecchio non vale più. Un refresh token già ruotato e
// presentato di nuovo (riuso: forse rubato) revoca il consenso con tutti i suoi token.
func (s *Service) RefreshOAuth(ctx context.Context, in OAuthRefreshInput) (*OAuthTokens, error) {
	if !strings.HasPrefix(in.RefreshToken, OAuthRefreshPrefix) || len(in.RefreshToken) > 128 {
		return nil, errInvalidGrant
	}
	h := hashSecret(in.RefreshToken)
	tenantID, err := s.tokenTenant(ctx, h)
	if err != nil {
		return nil, err
	}
	if tenantID == "" {
		return nil, errInvalidGrant
	}
	var out *OAuthTokens
	var reused bool
	err = s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var grantID string
		var expires time.Time
		var used *time.Time
		err := tx.QueryRow(ctx, `select grant_id, expires_at, used_at from oauth_tokens
			where token_hash = $1 and kind = 'refresh' for update`, h).Scan(&grantID, &expires, &used)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvalidGrant
		}
		if err != nil {
			return err
		}
		g, err := loadGrant(ctx, tx, grantID)
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare([]byte(g.ClientID), []byte(in.ClientID)) != 1 {
			return oauthErr(400, "invalid_grant", "il refresh token non è stato emesso per questo client")
		}
		if used != nil {
			reused = true
			if _, err := revokeGrant(ctx, tx, grantID, "reuse"); err != nil {
				return err
			}
			return audit.Append(ctx, tx, audit.Event{Action: "oauth.refresh_reuse", EntityType: "oauth_grant", EntityID: grantID, ActorMemberID: g.MemberID, IP: in.IP,
				Payload: map[string]any{"client_id": g.ClientID}})
		}
		if time.Now().After(expires) || !g.Usable {
			return errInvalidGrant
		}
		if in.Resource != "" && in.Resource != g.Resource {
			return oauthErr(400, "invalid_target", "la risorsa non è quella autorizzata")
		}
		if in.Scope != "" {
			write, err := parseScope(in.Scope)
			if err != nil {
				return err
			}
			if write && g.ReadOnly {
				return oauthErr(400, "invalid_scope", "lo scope chiesto è più ampio di quello autorizzato")
			}
		}
		if _, err := tx.Exec(ctx, "update oauth_tokens set used_at = now() where token_hash = $1", h); err != nil {
			return err
		}
		out, err = issueTokens(ctx, tx, tenantID, g)
		return err
	})
	if reused && err == nil {
		return nil, oauthErr(400, "invalid_grant", "refresh token già usato: il collegamento è stato revocato")
	}
	if err != nil {
		return nil, err
	}
	s.touchClient(ctx, in.ClientID)
	return out, nil
}

// RevokeOAuthToken revoca un token (RFC 7009): un refresh token revoca il consenso con tutti i
// suoi token, un access token solo sé stesso. Un token sconosciuto non è un errore. Se il client
// indicato non è quello del token non si revoca niente.
func (s *Service) RevokeOAuthToken(ctx context.Context, token, clientID string, ip netip.Addr) error {
	if len(token) > 128 || !(strings.HasPrefix(token, OAuthAccessPrefix) || strings.HasPrefix(token, OAuthRefreshPrefix)) {
		return nil
	}
	h := hashSecret(token)
	tenantID, err := s.tokenTenant(ctx, h)
	if err != nil || tenantID == "" {
		return err
	}
	return s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var grantID, kind, client, member string
		err := tx.QueryRow(ctx, `select t.grant_id, t.kind, g.client_id, g.member_id from oauth_tokens t
			join oauth_grants g on g.tenant_id = t.tenant_id and g.id = t.grant_id where t.token_hash = $1`, h).Scan(&grantID, &kind, &client, &member)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if clientID != "" && subtle.ConstantTimeCompare([]byte(clientID), []byte(client)) != 1 {
			return nil
		}
		switch kind {
		case "refresh":
			if _, err := revokeGrant(ctx, tx, grantID, "client"); err != nil {
				return err
			}
		case "access":
			if _, err := tx.Exec(ctx, "delete from oauth_tokens where token_hash = $1", h); err != nil {
				return err
			}
		default:
			return nil
		}
		return audit.Append(ctx, tx, audit.Event{Action: "oauth.token_revoke", EntityType: "oauth_grant", EntityID: grantID, ActorMemberID: member, IP: ip,
			Payload: map[string]any{"client_id": client, "kind": kind}})
	})
}

// AuthenticateOAuth risolve un access token OAuth in un Principal legato al tenant del consenso,
// con i permessi attuali del membro (solo quelli di lettura se il consenso è di sola lettura).
// Il chiamante deve accettarlo solo sulla risorsa del token (OAuthAudience).
func (s *Service) AuthenticateOAuth(ctx context.Context, raw string) (*Principal, error) {
	if !strings.HasPrefix(raw, OAuthAccessPrefix) || len(raw) > 128 {
		return nil, ErrTokenInvalid
	}
	h := hashSecret(raw)
	tenantID, err := s.tokenTenant(ctx, h)
	if err != nil {
		return nil, err
	}
	if tenantID == "" {
		return nil, ErrTokenInvalid
	}
	p := &Principal{AuthMethod: "oauth"}
	var (
		m        Membership
		readOnly bool
	)
	err = s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if err := resolveOAuthGrant(ctx, tx, h, p, &m, &readOnly); err != nil {
			return err
		}
		// Ultimo uso al più una volta al minuto, per non scrivere a ogni richiesta.
		if _, err := tx.Exec(ctx, `update oauth_grants set last_used_at = now() where id = $1
			and (last_used_at is null or last_used_at < now() - interval '1 minute')`, p.TokenID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "select email, display_name from accounts where id = $1", p.AccountID).Scan(&p.Email, &p.DisplayName)
	})
	if err != nil {
		return nil, err
	}
	m.TenantID, m.Status = tenantID, "active"
	p.Tenants = []Membership{m}
	if err := s.loadTenant(ctx, p, m); err != nil {
		return nil, err
	}
	if readOnly {
		restrictOAuthReadOnly(p)
	}
	return p, nil
}

func restrictOAuthReadOnly(p *Principal) {
	p.Permissions = readOnlyPermissions(p.Permissions)
	// Il consenso limita anche le deleghe sulle unità e sulle loro antenate.
	for perm := range p.UnitPermissions {
		if !strings.HasSuffix(perm, ".read") {
			delete(p.UnitPermissions, perm)
			delete(p.UnitReach, perm)
		}
	}
}

func resolveOAuthGrant(ctx context.Context, tx pgx.Tx, h []byte, p *Principal, m *Membership, readOnly *bool) error {
	var usable bool
	err := tx.QueryRow(ctx, `select g.id, g.client_id, g.resource, g.read_only, g.member_id, m.account_id, m.member_type, t.slug, t.name,
				g.revoked_at is null and g.expires_at > now() and c.revoked_at is null
				and m.status = 'active' and m.account_id is not null and (m.access_until is null or m.access_until > now())
				and t.status = 'active' and (select enabled from oauth_settings)
				and coalesce((select enabled from mcp_oauth_settings where tenant_id = app_tenant()), true)
			from oauth_tokens tk
			join oauth_grants g on g.tenant_id = tk.tenant_id and g.id = tk.grant_id
			join oauth_clients c on c.id = g.client_id
			join members m on m.tenant_id = g.tenant_id and m.id = g.member_id
			join tenants t on t.id = g.tenant_id
			where tk.token_hash = $1 and tk.kind = 'access' and tk.expires_at > now()`, h).
		Scan(&p.TokenID, &p.OAuthClientID, &p.OAuthAudience, readOnly, &m.MemberID, &p.AccountID, &m.MemberType, &m.Slug, &m.Name, &usable)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTokenInvalid
	}
	if err != nil {
		return err
	}
	if !usable {
		return ErrTokenInvalid
	}
	return nil
}

// ---------------------------------------------------------------------
// App collegate
// ---------------------------------------------------------------------

// OAuthGrant è un'app collegata come la vedono la persona e chi amministra.
type OAuthGrant struct {
	ID           string     `json:"id"`
	ClientID     string     `json:"client_id"`
	ClientName   string     `json:"client_name"`
	RedirectHost string     `json:"redirect_host"`
	ReadOnly     bool       `json:"read_only"`
	MemberID     string     `json:"member_id"`
	MemberName   string     `json:"member_name,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
	// ClientRevoked: il superamministratore ha revocato il client (il collegamento non funziona più).
	ClientRevoked bool `json:"client_revoked"`
}

func listGrants(ctx context.Context, tx pgx.Tx, memberID string) ([]OAuthGrant, error) {
	rows, err := tx.Query(ctx, `select g.id, g.client_id, c.name, c.redirect_uris, g.read_only, g.member_id, coalesce(m.display_name, ''),
			g.created_at, g.expires_at, g.last_used_at, c.revoked_at is not null
		from oauth_grants g
		join oauth_clients c on c.id = g.client_id
		join members m on m.tenant_id = g.tenant_id and m.id = g.member_id
		where g.revoked_at is null and g.expires_at > now() and ($1::uuid is null or g.member_id = $1)
		order by coalesce(g.last_used_at, g.created_at) desc limit 500`, sqlval.Nullable(memberID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OAuthGrant{}
	for rows.Next() {
		var g OAuthGrant
		var uris []string
		if err := rows.Scan(&g.ID, &g.ClientID, &g.ClientName, &uris, &g.ReadOnly, &g.MemberID, &g.MemberName, &g.CreatedAt, &g.ExpiresAt, &g.LastUsedAt, &g.ClientRevoked); err != nil {
			return nil, err
		}
		if hs := redirectHosts(uris); len(hs) > 0 {
			g.RedirectHost = hs[0]
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ListOAuthGrants sono le app collegate della persona nell'organizzazione attiva.
func (s *Service) ListOAuthGrants(ctx context.Context, p *Principal) ([]OAuthGrant, error) {
	var out []OAuthGrant
	err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = listGrants(ctx, tx, p.MemberID)
		return err
	})
	return out, err
}

// ListTenantOAuthGrants sono le app collegate di tutte le persone dell'organizzazione (chi amministra).
func (s *Service) ListTenantOAuthGrants(ctx context.Context, p *Principal) ([]OAuthGrant, error) {
	var out []OAuthGrant
	err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = listGrants(ctx, tx, "")
		return err
	})
	return out, err
}

// RevokeOAuthGrant scollega un'app: la persona le sue, chi amministra (admin) quelle di tutti.
func (s *Service) RevokeOAuthGrant(ctx context.Context, p *Principal, id string, admin bool, ip netip.Addr) error {
	if !uuidRe.MatchString(id) {
		return ErrOAuthNotFound
	}
	return s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var member, client string
		err := tx.QueryRow(ctx, "select member_id, client_id from oauth_grants where id = $1 and revoked_at is null for update", id).Scan(&member, &client)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !admin && member != p.MemberID) {
			return ErrOAuthNotFound
		}
		if err != nil {
			return err
		}
		reason := "person"
		if admin && member != p.MemberID {
			reason = "admin"
		}
		if _, err := revokeGrant(ctx, tx, id, reason); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Event{Action: "oauth.grant_revoke", EntityType: "oauth_grant", EntityID: id,
			ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: ip, Payload: map[string]any{"client_id": client, "member_id": member, "reason": reason}})
	})
}

// TenantOAuthEnabled dice se l'OAuth del server MCP è acceso nell'organizzazione attiva.
func (s *Service) TenantOAuthEnabled(ctx context.Context, p *Principal) (mcpOn, oauthOn bool, err error) {
	err = s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		mcpOn, oauthOn, err = tenantOAuthOpen(ctx, tx)
		return err
	})
	return
}

// SetTenantOAuth accende o spegne l'OAuth del server MCP nell'organizzazione: spento, i token
// emessi smettono di valere subito e la pagina del consenso non la propone.
func (s *Service) SetTenantOAuth(ctx context.Context, p *Principal, enabled bool, ip netip.Addr) error {
	return s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into mcp_oauth_settings (tenant_id, enabled) values ($1, $2)
			on conflict (tenant_id) do update set enabled = excluded.enabled, updated_at = now()`, p.TenantID, enabled); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Event{Action: "oauth.tenant_settings", EntityType: "mcp_oauth_settings",
			ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: ip, Payload: map[string]any{"enabled": enabled}})
	})
}

// PurgeOAuth cancella richieste e token scaduti, consensi vecchi e client mai usati (oauth_purge).
func (s *Service) PurgeOAuth(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "select oauth_purge()").Scan(&n)
	})
	return n, err
}
