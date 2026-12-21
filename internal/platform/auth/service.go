package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/secretbox"
)

var (
	ErrInvalidCredentials = errors.New("email o password non validi")
	ErrNoSession          = errors.New("sessione assente o scaduta")
	ErrNotMember          = errors.New("non sei membro di questo tenant")
	ErrRateLimited        = errors.New("troppi tentativi: riprova tra qualche minuto")
	ErrPasswordDisabled   = errors.New("l'accesso con password è disattivato: usa l'accesso unico (SSO)")
	// ErrTenantSuspended: l'organizzazione è sospesa dal superamministratore; i dati restano, l'accesso no.
	ErrTenantSuspended = errors.New("l'organizzazione è sospesa")
)

type Service struct {
	db      *db.DB
	ttl     time.Duration
	limiter *limiter
	// passwordOff: solo SSO (REGIA_OIDC_ONLY); la password resta per gli amministratori di piattaforma.
	passwordOff bool
	// box cifra i segreti TOTP con la chiave applicativa (SetSecretBox); mfaLimiter
	// limita i codici sbagliati per account (mfa.go).
	box        *secretbox.Box
	mfaLimiter *limiter
	// oidcHook collega il login OIDC alle organizzazioni (SetOIDCHook, oidc.go).
	oidcHook OIDCHook
}

// DisablePasswordLogin attiva la modalità "solo SSO": il login con password è rifiutato,
// tranne per gli amministratori di piattaforma (accesso di emergenza se l'IdP non risponde).
func (s *Service) DisablePasswordLogin(off bool) { s.passwordOff = off }

// PasswordLoginDisabled dice se è attiva la modalità "solo SSO".
func (s *Service) PasswordLoginDisabled() bool { return s.passwordOff }

func NewService(d *db.DB, ttl time.Duration) *Service {
	// Senza SetSecretBox la chiave è casuale in memoria: i segreti MFA non sopravvivono al
	// riavvio. serve.go imposta sempre quella della cartella dati.
	return &Service{db: d, ttl: ttl, limiter: newLimiter(10, 15*time.Minute), box: secretbox.Random(),
		mfaLimiter: newLimiter(mfaMaxAttempts, 15*time.Minute)}
}

// Membership è un tenant a cui l'account può accedere.
type Membership struct {
	TenantID   string `json:"tenant_id"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	MemberID   string `json:"member_id"`
	MemberType string `json:"member_type"`
	// Status è lo stato dell'organizzazione: «active», «suspended» o «offboarding».
	// Solo quelle attive si possono usare (Active).
	Status string `json:"status"`
}

// Active dice se l'organizzazione è utilizzabile (non sospesa né in chiusura).
func (m Membership) Active() bool { return m.Status == "active" }

// Principal è chi sta facendo la richiesta, con il tenant attivo già verificato.
type Principal struct {
	governance      rbac.Rules
	SessionID       string
	AccountID       string
	Email           string
	DisplayName     string
	IsPlatformAdmin bool
	Tenants         []Membership
	// Valorizzati solo se c'è un tenant attivo di cui l'account è membro.
	TenantID    string
	MemberID    string
	MemberType  string
	Permissions []string
	// UnitPermissions: per ogni permesso dato da incarichi su unità, le unità coperte.
	UnitPermissions map[string][]string
	// UnitReach: per gli stessi permessi, le unità coperte e le loro antenate. Un elemento condiviso
	// con un'unità vale per chi ha il permesso su quell'unità o su una sua sotto-unità.
	UnitReach map[string][]string
	// AuthMethod è come si è autenticata la richiesta: "password", "oidc" (sessione), "token"
	// (token API personale) o "oauth" (access token OAuth del server MCP, oauth.go).
	AuthMethod string
	// TokenID è valorizzato se la richiesta usa un token API (niente sessione né cookie); con
	// un access token OAuth è l'id del consenso.
	TokenID string
	// OAuthClientID e OAuthAudience: client e risorsa dell'access token OAuth (vuoti altrimenti).
	OAuthClientID string
	OAuthAudience string
	// MFA: la sessione è passata dal secondo fattore locale o attestato dal gestore di identità.
	MFA bool
	// Impersonator: chi c'è davvero dietro la sessione, quando un amministratore sta simulando
	// questa persona (impersonate.go). Nil per una sessione normale e per i token.
	Impersonator *Impersonator
	// Preview rimane vero per la richiesta corrente anche se il profilo non è più attivo.
	// Una scrittura partita in anteprima non deve riuscire come amministratore.
	Preview bool
}

func (p *Principal) Can(perm string) bool { return p.TenantID != "" && rbac.Has(p.Permissions, perm) }

// Login verifica le credenziali e crea una sessione. Restituisce il token da mettere nel cookie.
func (s *Service) Login(ctx context.Context, email, password string, ip netip.Addr, userAgent string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	key := email + "|" + ip.String()
	if !s.limiter.allow(key) {
		return "", ErrRateLimited
	}
	var (
		accountID string
		hash      *string
		admin     bool
	)
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "select id, password_hash, is_platform_admin from accounts where lower(email) = $1", email).Scan(&accountID, &hash, &admin)
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && hash == nil) {
		_, _ = VerifyPassword(dummyHash(), password) // stesso tempo di risposta
		s.auditLoginFailure(ctx, "", email, ip)
		return "", ErrInvalidCredentials
	}
	if err != nil {
		return "", err
	}
	ok, err := VerifyPassword(*hash, password)
	if err != nil {
		return "", err
	}
	if !ok {
		s.auditLoginFailure(ctx, accountID, email, ip)
		return "", ErrInvalidCredentials
	}
	s.limiter.reset(key)
	// Solo SSO: si controlla dopo la password, così la risposta non rivela chi è amministratore.
	if s.passwordOff && !admin {
		s.auditLoginFailure(ctx, accountID, email, ip)
		return "", ErrPasswordDisabled
	}
	// Secondo fattore (mfa.go): con l'MFA attiva, o obbligatoria per la politica di un
	// tenant, la sessione nasce solo dopo il codice. Restituisce *MFARequiredError.
	if err := s.mfaGate(ctx, accountID, ip, userAgent); err != nil {
		return "", err
	}
	return s.newSession(ctx, accountID, "password", false, ip, userAgent)
}

// newSession crea la sessione di un account già autenticato (password o OIDC) e
// restituisce il token da mettere nel cookie.
func (s *Service) newSession(ctx context.Context, accountID, method string, mfa bool, ip netip.Addr, userAgent string) (string, error) {
	token, tokenHash, err := newToken()
	if err != nil {
		return "", err
	}
	err = s.db.Global(ctx, func(tx pgx.Tx) error {
		// Tenant attivo iniziale: l'ultimo usato, se l'account ne è ancora membro; altrimenti
		// il primo disponibile (in ordine di nome).
		var first *string
		var supplier bool
		if err := tx.QueryRow(ctx, `select m.tenant_id, bool_or(m.member_type = 'supplier') over () from account_memberships($1) m
			left join accounts a on a.id = $1 and a.last_tenant_id = m.tenant_id
			where m.status = 'active'
			order by (a.id is null), m.name limit 1`, accountID).Scan(&first, &supplier); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if supplier && !mfa {
			return ErrNoSession
		}
		if _, err := tx.Exec(ctx,
			`insert into sessions (id, account_id, token_hash, active_tenant_id, ip, user_agent, expires_at, auth_method, mfa)
			 values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			db.NewID(), accountID, tokenHash, first, ipOrNil(ip), clip.Bytes(userAgent, 400), time.Now().Add(s.ttl), method, mfa); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "update accounts set last_login_at = now() where id = $1", accountID); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Event{Action: "auth.login", EntityType: "account", EntityID: accountID, ActorAccountID: accountID, IP: ip,
			Payload: map[string]any{"method": method, "mfa": mfa}})
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) auditLoginFailure(ctx context.Context, accountID, email string, ip netip.Addr) {
	_ = s.db.Global(ctx, func(tx pgx.Tx) error {
		// Si registra il dominio dell'email, non l'indirizzo: niente dati personali nell'audit.
		domain := ""
		if i := strings.LastIndexByte(email, '@'); i >= 0 {
			domain = email[i+1:]
		}
		return audit.Append(ctx, tx, audit.Event{
			Action: "auth.login_failed", EntityType: "account", EntityID: accountID,
			ActorAccountID: accountID, IP: ip, Payload: map[string]any{"email_domain": domain},
		})
	})
}

// Authenticate risolve il token del cookie in un Principal.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	if token == "" {
		return nil, ErrNoSession
	}
	h := sha256.Sum256([]byte(token))
	p := &Principal{}
	var active, simulated *string
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			`select s.id, a.id, a.email, a.display_name, a.is_platform_admin, s.active_tenant_id, s.auth_method, s.mfa,
			        s.impersonated_account_id, s.impersonation_read_only
			 from sessions s join accounts a on a.id = s.account_id
			 where s.token_hash = $1 and s.expires_at > now()`, h[:]).
			Scan(&p.SessionID, &p.AccountID, &p.Email, &p.DisplayName, &p.IsPlatformAdmin, &active, &p.AuthMethod, &p.MFA, &simulated, &p.Preview)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSession
		}
		if err != nil {
			return err
		}
		p.Tenants, err = memberships(ctx, tx, p.AccountID)
		return err
	})
	if err != nil {
		return nil, err
	}
	// Il cambio di profilo vale anche per le sessioni già aperte. Come al login
	// con password il requisito vale per l'account, prima della scelta del tenant.
	if !p.MFA && slices.ContainsFunc(p.Tenants, func(m Membership) bool {
		return m.Active() && m.MemberType == "supplier"
	}) {
		return nil, ErrNoSession
	}
	if active != nil {
		for _, m := range p.Tenants {
			if m.TenantID != *active {
				continue
			}
			if m.Active() {
				if err := s.loadTenant(ctx, p, m); err != nil {
					return nil, err
				}
			} else if err := s.fallbackTenant(ctx, p); err != nil {
				return nil, err
			}
			break
		}
	}
	if simulated != nil && active != nil && *active != p.TenantID {
		// In caso di passaggio automatico a un'altra organizzazione la simulazione
		// si interrompe anche se entrambe le persone sono iscritte anche lì.
		return s.impersonated(ctx, p, "")
	}
	if simulated == nil && p.Preview {
		// L'account simulato è stato eliminato (on delete set null).
		return s.impersonated(ctx, p, "")
	}
	if simulated != nil {
		// Un amministratore sta simulando un'altra persona (impersonate.go): la richiesta è la sua.
		return s.impersonated(ctx, p, *simulated)
	}
	return p, nil
}

// fallbackTenant: l'organizzazione attiva della sessione è stata sospesa. La sessione perde
// subito l'accesso a quella e passa alla prima organizzazione attiva dell'account (per nome);
// se non ce ne sono resta senza organizzazione attiva e l'interfaccia lo spiega.
func (s *Service) fallbackTenant(ctx context.Context, p *Principal) error {
	var next *Membership
	for i := range p.Tenants {
		if p.Tenants[i].Active() {
			next = &p.Tenants[i]
			break
		}
	}
	var id any
	if next != nil {
		id = next.TenantID
	}
	if err := s.db.Global(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "update sessions set active_tenant_id = $1, impersonated_account_id = null, impersonation_read_only = false where id = $2", id, p.SessionID)
		return err
	}); err != nil {
		return err
	}
	if next == nil {
		return nil
	}
	return s.loadTenant(ctx, p, *next)
}

// Il token conserva solo la prova del secondo fattore della sessione di emissione.
// Un consenso OAuth per MCP non è una credenziale per il portale del fornitore.
func requireSupplierProof(ctx context.Context, tx pgx.Tx, p *Principal, m Membership) error {
	if p.TokenID == "" {
		if p.MFA || p.Impersonator != nil {
			return nil
		}
		return ErrNoSession
	}
	if p.AuthMethod != "token" {
		return ErrTokenInvalid
	}
	var verified bool
	if err := tx.QueryRow(ctx, `select exists(select from api_tokens
		where id = $1 and member_id = $2 and mfa_verified)`, p.TokenID, m.MemberID).Scan(&verified); err != nil {
		return err
	}
	if !verified {
		return ErrTokenInvalid
	}
	return nil
}

// loadTenant carica i permessi del membro nel tenant: ruoli assegnati direttamente
// o tramite gruppo, a livello di tenant (i ruoli per spazio arrivano con gli spazi).
func (s *Service) loadTenant(ctx context.Context, p *Principal, m Membership) error {
	if m.MemberType == "supplier" {
		// Un fornitore non ha permessi dell'organizzazione: vede solo il suo perimetro (portale
		// del fornitore, internal/api/suppliers.go), anche se qualcuno gli avesse dato un ruolo. Fa eccezione
		// un ruolo segnato «assegnabile a un esterno» (il revisore esterno), con la sua scadenza.
		return s.db.InTenant(ctx, m.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
			if err := requireSupplierProof(ctx, tx, p, m); err != nil {
				return err
			}
			perms, err := externalPermissions(ctx, tx, m.MemberID)
			p.TenantID, p.MemberID, p.MemberType, p.Permissions = m.TenantID, m.MemberID, m.MemberType, perms
			return err
		})
	}
	return s.db.InTenant(ctx, m.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		return loadMemberPermissions(ctx, tx, p, m)
	})
}

// MemberPermissions risolve i permessi di un membro attivo già verificato nella transazione
// del tenant, con lo stesso calcolo dell'autenticazione. Non apre né cambia sessioni.
func MemberPermissions(ctx context.Context, tx pgx.Tx, m Membership) ([]string, error) {
	if m.MemberType == "supplier" {
		return externalPermissions(ctx, tx, m.MemberID)
	}
	perms, _, err := orgPermissions(ctx, tx, m.MemberID)
	return perms, err
}

// PermissionsOf: come MemberPermissions, per un membro di cui si conosce solo l'id. È l'unico
// calcolo dei permessi d'organizzazione: lo usano anche i token OAuth, il controllo «nessuno dà
// diritti che non ha» e la doppia firma, così una regola nuova vale ovunque.
func PermissionsOf(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	var typ string
	if err := tx.QueryRow(ctx, `select coalesce((select member_type from members where id = $1::uuid), 'supplier')`, memberID).Scan(&typ); err != nil {
		return nil, err
	}
	return MemberPermissions(ctx, tx, Membership{MemberID: memberID, MemberType: typ})
}

func loadMemberPermissions(ctx context.Context, tx pgx.Tx, p *Principal, m Membership) error {
	perms, rules, err := orgPermissions(ctx, tx, m.MemberID)
	if err != nil {
		return err
	}
	p.governance = rules
	p.TenantID, p.MemberID, p.MemberType, p.Permissions = m.TenantID, m.MemberID, m.MemberType, perms
	p.UnitPermissions, p.UnitReach, err = loadUnitPermissions(ctx, tx, m.MemberID)
	return err
}

// orgPermissions: ruoli d'organizzazione tenuti di persona, per gruppo o per unità; i ruoli diretti
// di chi si sostituisce per «tutto», mai quelli che amministrano o gestiscono gli accessi; le implicazioni di compatibilità.
func orgPermissions(ctx context.Context, tx pgx.Tx, memberID string) ([]string, rbac.Rules, error) {
	rows, err := tx.Query(ctx, `
			select distinct unnest(r.permissions)
			from role_assignments ra
			join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
			  and assignment_active(ra.valid_from, ra.expires_at)
			  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, $1)
			union
			select distinct unnest(r.permissions)
			from role_assignments ra
			join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
			  and assignment_active(ra.valid_from, ra.expires_at)
			  and ra.member_id in (select substituted_members($1))
			  and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import']`, memberID)
	if err != nil {
		return nil, rbac.Rules{}, err
	}
	perms, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, rbac.Rules{}, err
	}
	rules, err := rbac.Governance(ctx, tx)
	if err != nil {
		return nil, rbac.Rules{}, err
	}
	out := rules.Permissions(perms)
	// tenant.admin vale "*": chi amministra passa ogni controllo, con motivo e registro dove la regola lo
	// chiede. Così nessun controllo lo tratta in modo diverso.
	if slices.Contains(out, rbac.TenantAdmin) && !slices.Contains(out, rbac.All) {
		out = append(out, rbac.All)
	}
	return out, rules, nil
}

// loadUnitPermissions calcola il perimetro degli incarichi su unità: per ogni permesso le unità
// coperte, sotto-unità comprese, e quelle raggiunte con le antenate. Amministrare e gestire gli
// accessi non si danno su un'unità.
func loadUnitPermissions(ctx context.Context, tx pgx.Tx, memberID string) (units, reach map[string][]string, err error) {
	rows, err := tx.Query(ctx, `
			select p, u::text[], unit_reach(u)::text[] from (
			  select p, perimeter_units($1, p) u from (select distinct unnest(g.permissions) as p from unit_grants($1) g) x
			  where unit_scoped_permission(p)
			) y`, memberID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	units, reach = map[string][]string{}, map[string][]string{}
	for rows.Next() {
		var perm string
		var covered, reached []string
		if err := rows.Scan(&perm, &covered, &reached); err != nil {
			return nil, nil, err
		}
		if len(covered) > 0 {
			units[perm], reach[perm] = covered, reached
		}
	}
	return units, reach, rows.Err()
}

// ForTenant dà una copia del principal con i permessi che la persona ha in un'altra organizzazione di
// cui è membro (senza cambiare quella attiva della sessione). Serve a leggere, per il selettore
// dell'organizzazione, che cosa la aspetta altrove. ErrNotMember se non ne fa parte.
func (s *Service) ForTenant(ctx context.Context, p *Principal, tenantID string) (*Principal, error) {
	for _, m := range p.Tenants {
		if m.TenantID != tenantID {
			continue
		}
		if !m.Active() {
			return nil, ErrTenantSuspended
		}
		cp := *p
		cp.Permissions = nil
		if err := s.loadTenant(ctx, &cp, m); err != nil {
			return nil, err
		}
		return &cp, nil
	}
	return nil, ErrNotMember
}

// ReloadTenants rilegge le organizzazioni dell'account (dopo un ingresso d'ufficio del superamministratore).
func (s *Service) ReloadTenants(ctx context.Context, p *Principal) error {
	return s.db.Global(ctx, func(tx pgx.Tx) error {
		var err error
		p.Tenants, err = memberships(ctx, tx, p.AccountID)
		return err
	})
}

// SwitchTenant cambia il tenant attivo della sessione, dopo aver verificato l'appartenenza.
func (s *Service) SwitchTenant(ctx context.Context, p *Principal, tenantID string) error {
	if p.Impersonator != nil {
		return ErrImpersonating
	}
	var target *Membership
	for i := range p.Tenants {
		if p.Tenants[i].TenantID == tenantID {
			target = &p.Tenants[i]
		}
	}
	if target == nil {
		return ErrNotMember
	}
	if !target.Active() {
		return ErrTenantSuspended
	}
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "update sessions set active_tenant_id = $1 where id = $2", tenantID, p.SessionID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "update accounts set last_tenant_id = $1 where id = $2", tenantID, p.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	return s.loadTenant(ctx, p, *target)
}

func (s *Service) Logout(ctx context.Context, p *Principal) error {
	return s.db.Global(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "delete from sessions where id = $1", p.SessionID); err != nil {
			return err
		}
		// Durante una simulazione esce chi è entrato davvero: la sessione è la sua.
		account := p.AccountID
		if p.Impersonator != nil {
			account = p.Impersonator.AccountID
		}
		return audit.Append(ctx, tx, audit.Event{Action: "auth.logout", EntityType: "account", EntityID: account, ActorAccountID: account})
	})
}

// PurgeExpired cancella le sessioni scadute (job periodico).
func (s *Service) PurgeExpired(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "delete from sessions where expires_at < now()")
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		// Secondi passi del login scaduti e link di reimpostazione vecchi (amministrazione).
		if _, err := tx.Exec(ctx, "delete from mfa_challenges where expires_at < now()"); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "delete from password_resets where expires_at < now() - interval '30 days'"); err != nil {
			return err
		}
		// OAuth del server MCP (migrazione 0161): richieste e token scaduti, client mai usati.
		_, err = tx.Exec(ctx, "select oauth_purge()")
		return err
	})
	return n, err
}

func memberships(ctx context.Context, tx pgx.Tx, accountID string) ([]Membership, error) {
	rows, err := tx.Query(ctx, "select tenant_id, slug, name, member_id, member_type, status from account_memberships($1)", accountID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Membership])
}

// newToken genera 32 byte casuali; nel database si salva solo lo sha256.
func newToken() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	t := base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(t))
	return t, h[:], nil
}

func ipOrNil(ip netip.Addr) any {
	if !ip.IsValid() {
		return nil
	}
	return ip.String()
}
