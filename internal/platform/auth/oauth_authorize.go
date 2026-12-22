package auth

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/auth/internal/authsql"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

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
