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
	"regia/internal/platform/auth/internal/authsql"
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
		var err error
		tenant, err = authsql.New(tx).OAuthTokenTenant(ctx, h)
		return err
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
	row, err := authsql.New(tx).LoadOAuthGrant(ctx, grantID)
	if err != nil {
		return nil, err
	}
	g := oauthGrantRow(row)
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
	q := authsql.New(tx)
	if err := q.InsertOAuthAccessRefresh(ctx, authsql.InsertOAuthAccessRefreshParams{TenantID: tenantID, GrantID: g.ID,
		AccessHash: ah, AccessExpires: now.Add(OAuthAccessTTL), RefreshHash: rh, RefreshExpires: now.Add(OAuthRefreshTTL)}); err != nil {
		return nil, err
	}
	if err := q.TouchOAuthGrant(ctx, g.ID); err != nil {
		return nil, err
	}
	return &OAuthTokens{AccessToken: access, RefreshToken: refresh, ExpiresIn: int(OAuthAccessTTL.Seconds()), Scope: grantScope(g.ReadOnly)}, nil
}

// revokeGrant revoca un consenso e cancella i suoi token (nel tenant della transazione).
func revokeGrant(ctx context.Context, tx pgx.Tx, grantID, reason string) (bool, error) {
	q := authsql.New(tx)
	n, err := q.RevokeOAuthGrantRow(ctx, authsql.RevokeOAuthGrantRowParams{Reason: reason, ID: grantID})
	if err != nil {
		return false, err
	}
	if err := q.DeleteGrantTokens(ctx, grantID); err != nil {
		return false, err
	}
	return n > 0, nil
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
		var err error
		out, reused, err = exchangeCodeInTx(ctx, tx, in, h, tenantID)
		return err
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

// exchangeCodeInTx blocca il codice, ne controlla le condizioni e ne emette i token; reused dice che il codice era già usato.
func exchangeCodeInTx(ctx context.Context, tx pgx.Tx, in OAuthCodeExchange, h []byte, tenantID string) (out *OAuthTokens, reused bool, err error) {
	q := authsql.New(tx)
	code, err := q.LockOAuthCode(ctx, h)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, errInvalidGrant
	}
	if err != nil {
		return nil, false, err
	}
	grantID, redirectURI, challenge, expires, used := code.GrantID, code.RedirectUri, code.CodeChallenge, code.ExpiresAt, code.UsedAt
	g, err := loadGrant(ctx, tx, grantID)
	if err != nil {
		return nil, false, err
	}
	if subtle.ConstantTimeCompare([]byte(g.ClientID), []byte(in.ClientID)) != 1 {
		return nil, false, oauthErr(400, "invalid_grant", "il codice non è stato emesso per questo client")
	}
	if used != nil {
		// Codice riusato: forse rubato. Si revoca il consenso con tutti i suoi token.
		return nil, true, revokeReusedGrant(ctx, tx, grantID, "code_reuse", "oauth.code_reuse", g, in.IP)
	}
	if err := checkCodeClaims(in, g, redirectURI, challenge, expires); err != nil {
		return nil, false, err
	}
	if err := q.MarkOAuthTokenUsed(ctx, h); err != nil {
		return nil, false, err
	}
	out, err = issueTokens(ctx, tx, tenantID, g)
	if err != nil {
		return nil, false, err
	}
	return out, false, audit.AppendPayload(ctx, tx, audit.Event{Action: "oauth.token_issue", EntityType: "oauth_grant", EntityID: grantID, ActorMemberID: g.MemberID, IP: in.IP},
		oauthTokenIssuePayload{ClientID: g.ClientID, ReadOnly: g.ReadOnly})
}

// revokeReusedGrant revoca il consenso di un codice o refresh token riusato e ne lascia traccia.
func revokeReusedGrant(ctx context.Context, tx pgx.Tx, grantID, reason, action string, g *oauthGrantRow, ip netip.Addr) error {
	if _, err := revokeGrant(ctx, tx, grantID, reason); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "oauth_grant", EntityID: grantID, ActorMemberID: g.MemberID, IP: ip},
		oauthClientPayload{ClientID: g.ClientID})
}

// checkCodeClaims verifica scadenza, redirect_uri, PKCE, risorsa e validità del consenso, in quest'ordine.
func checkCodeClaims(in OAuthCodeExchange, g *oauthGrantRow, redirectURI, challenge string, expires time.Time) error {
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
	return nil
}

func (s *Service) touchClient(ctx context.Context, clientID string) {
	_ = s.db.Global(ctx, func(tx pgx.Tx) error {
		return authsql.New(tx).TouchOAuthClientHourly(ctx, clientID)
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
		var err error
		out, reused, err = refreshInTx(ctx, tx, in, h, tenantID)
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

// refreshInTx blocca il refresh token, ne controlla le condizioni e ne emette di nuovi; reused dice che era già ruotato.
func refreshInTx(ctx context.Context, tx pgx.Tx, in OAuthRefreshInput, h []byte, tenantID string) (out *OAuthTokens, reused bool, err error) {
	q := authsql.New(tx)
	refresh, err := q.LockOAuthRefresh(ctx, h)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, errInvalidGrant
	}
	if err != nil {
		return nil, false, err
	}
	grantID, expires, used := refresh.GrantID, refresh.ExpiresAt, refresh.UsedAt
	g, err := loadGrant(ctx, tx, grantID)
	if err != nil {
		return nil, false, err
	}
	if subtle.ConstantTimeCompare([]byte(g.ClientID), []byte(in.ClientID)) != 1 {
		return nil, false, oauthErr(400, "invalid_grant", "il refresh token non è stato emesso per questo client")
	}
	if used != nil {
		return nil, true, revokeReusedGrant(ctx, tx, grantID, "reuse", "oauth.refresh_reuse", g, in.IP)
	}
	if err := checkRefreshClaims(in, g, expires); err != nil {
		return nil, false, err
	}
	if err := q.MarkOAuthTokenUsed(ctx, h); err != nil {
		return nil, false, err
	}
	out, err = issueTokens(ctx, tx, tenantID, g)
	return out, false, err
}

// checkRefreshClaims verifica scadenza, validità, risorsa e scope chiesti rispetto al consenso.
func checkRefreshClaims(in OAuthRefreshInput, g *oauthGrantRow, expires time.Time) error {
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
	return nil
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
		q := authsql.New(tx)
		owner, err := q.OAuthTokenOwner(ctx, h)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		grantID, kind, client, member := owner.GrantID, owner.Kind, owner.ClientID, owner.MemberID
		if clientID != "" && subtle.ConstantTimeCompare([]byte(clientID), []byte(client)) != 1 {
			return nil
		}
		switch kind {
		case "refresh":
			if _, err := revokeGrant(ctx, tx, grantID, "client"); err != nil {
				return err
			}
		case "access":
			if err := q.DeleteOAuthToken(ctx, h); err != nil {
				return err
			}
		default:
			return nil
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "oauth.token_revoke", EntityType: "oauth_grant", EntityID: grantID, ActorMemberID: member, IP: ip},
			oauthTokenRevokePayload{ClientID: client, Kind: kind})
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
		q := authsql.New(tx)
		if err := q.TouchOAuthGrantMinutely(ctx, p.TokenID); err != nil {
			return err
		}
		acc, err := q.AccountEmailName(ctx, p.AccountID)
		p.Email, p.DisplayName = acc.Email, acc.DisplayName
		return err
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
	row, err := authsql.New(tx).ResolveOAuthAccess(ctx, h)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTokenInvalid
	}
	if err != nil {
		return err
	}
	if !row.Usable {
		return ErrTokenInvalid
	}
	p.TokenID, p.OAuthClientID, p.OAuthAudience, *readOnly = row.ID, row.ClientID, row.Resource, row.ReadOnly
	m.MemberID, p.AccountID, m.MemberType, m.Slug, m.Name = row.MemberID, row.AccountID, row.MemberType, row.Slug, row.Name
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
	rows, err := authsql.New(tx).ListOAuthGrants(ctx, sqlval.OptionalString(memberID))
	if err != nil {
		return nil, err
	}
	out := make([]OAuthGrant, 0, len(rows))
	for _, r := range rows {
		g := OAuthGrant{ID: r.ID, ClientID: r.ClientID, ClientName: r.ClientName, ReadOnly: r.ReadOnly, MemberID: r.MemberID, MemberName: r.MemberName,
			CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, LastUsedAt: r.LastUsedAt, ClientRevoked: r.ClientRevoked}
		if hs := redirectHosts(r.RedirectUris); len(hs) > 0 {
			g.RedirectHost = hs[0]
		}
		out = append(out, g)
	}
	return out, nil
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
		owner, err := authsql.New(tx).LockOAuthGrantOwner(ctx, id)
		member, client := owner.MemberID, owner.ClientID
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
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "oauth.grant_revoke", EntityType: "oauth_grant", EntityID: id,
			ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: ip}, oauthGrantRevokePayload{ClientID: client, MemberID: member, Reason: reason})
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
		if err := authsql.New(tx).UpsertTenantOAuth(ctx, authsql.UpsertTenantOAuthParams{TenantID: p.TenantID, Enabled: enabled}); err != nil {
			return err
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "oauth.tenant_settings", EntityType: "mcp_oauth_settings",
			ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: ip}, enabledPayload{Enabled: enabled})
	})
}

// PurgeOAuth cancella richieste e token scaduti, consensi vecchi e client mai usati (oauth_purge).
func (s *Service) PurgeOAuth(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		var err error
		n, err = authsql.New(tx).PurgeOAuthData(ctx)
		return err
	})
	return n, err
}
