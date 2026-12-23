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
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/auth/internal/authsql"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Token API personali: "Authorization: Bearer myt_…".
//   - Il token è casuale (32 byte) con prefisso myt_; nel database c'è solo lo sha256.
//     Si mostra una volta sola, alla creazione.
//   - Vale nel tenant in cui è stato creato, per il membro che l'ha creato.
//   - Permessi: quelli attuali del membro intersecati con quelli del token (vuoti = tutti).
//     Un token con soli permessi di lettura è in sola lettura: il middleware rifiuta ogni
//     richiesta che modifica, anche quelle che dipendono da un'assegnazione e non da un
//     permesso (per esempio le decisioni di approvazione).
//   - Scadenza obbligatoria: 90 giorni di default, al massimo un anno.

const (
	// TokenPrefix apre ogni token API personale, così si riconosce e i controlli dei segreti lo trovano.
	TokenPrefix = "myt_"
	// DefaultTokenTTL è la durata, in giorni, di un token API se chi lo crea non ne indica una.
	DefaultTokenTTL = 90
	// MaxTokenTTL è la durata massima, in giorni, di un token API: la scadenza è obbligatoria e non supera un anno.
	MaxTokenTTL = 365
	maxTokens   = 50 // per membro
)

var (
	// ErrTokenInvalid: il token API non esiste, è scaduto o è stato revocato; il messaggio non dice quale caso.
	ErrTokenInvalid = errors.New("token API non valido, scaduto o revocato")
	// ErrTokenNotFound: il token da revocare o leggere non esiste tra quelli della persona.
	ErrTokenNotFound = errors.New("token inesistente")
)

// TokenInputError è un dato non valido nella creazione di un token.
type TokenInputError struct{ Field, Msg string }

// Error restituisce il messaggio per il campo sbagliato.
func (e *TokenInputError) Error() string { return e.Msg }

// APIToken è un token come appare nell'elenco (mai il segreto).
type APIToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Hint       string     `json:"hint"`
	Scopes     []string   `json:"scopes"`
	ExpiresAt  time.Time  `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// TokenScopes sono i permessi che il membro può dare a un suo token.
func TokenScopes(p *Principal) []string {
	if rbac.Has(p.Permissions, rbac.All) {
		return slices.Clone(rbac.Known)
	}
	out := slices.Clone(p.Permissions)
	slices.Sort(out)
	return out
}

// ReadOnly dice se la richiesta usa un token con soli permessi di lettura.
func (p *Principal) ReadOnly() bool {
	if p.TokenID == "" {
		return false
	}
	for _, perm := range p.Permissions {
		if !strings.HasSuffix(perm, ".read") {
			return false
		}
	}
	// Anche un permesso di scrittura su alcune unità rende il token uno che scrive.
	for perm, units := range p.UnitPermissions {
		if len(units) > 0 && !strings.HasSuffix(perm, ".read") {
			return false
		}
	}
	return true
}

// CreateToken crea un token per il membro nel tenant attivo e restituisce il segreto.
// Va chiamata solo da una sessione (non da un altro token).
func (s *Service) CreateToken(ctx context.Context, p *Principal, name string, days int, scopes []string, ip netip.Addr) (string, APIToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return "", APIToken{}, &TokenInputError{"name", "serve un nome (al massimo 80 caratteri)"}
	}
	if days == 0 {
		days = DefaultTokenTTL
	}
	if days < 1 || days > MaxTokenTTL {
		return "", APIToken{}, &TokenInputError{"expires_in_days", "la scadenza va da 1 a 365 giorni"}
	}
	clean := []string{}
	for _, sc := range scopes {
		sc = strings.TrimSpace(sc)
		if sc == rbac.All {
			// "*" equivale a nessuna riduzione: i permessi restano quelli del membro.
			clean = []string{}
			break
		}
		if !rbac.Has(p.Permissions, sc) {
			return "", APIToken{}, &TokenInputError{"scopes", "permesso non concesso al tuo profilo: " + sc}
		}
		if !slices.Contains(clean, sc) {
			clean = append(clean, sc)
		}
	}
	slices.Sort(clean)

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", APIToken{}, err
	}
	secret := TokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(secret))
	t := APIToken{ID: db.NewID(), Name: name, Hint: secret[:len(TokenPrefix)+6], Scopes: clean,
		ExpiresAt: time.Now().Add(time.Duration(days) * 24 * time.Hour).Truncate(time.Second), CreatedAt: time.Now()}
	err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := authsql.New(tx)
		n, err := q.CountAPITokens(ctx, p.MemberID)
		if err != nil {
			return err
		}
		if n >= maxTokens {
			return &TokenInputError{"name", "hai già 50 token: revocane qualcuno"}
		}
		if err := q.InsertAPIToken(ctx, authsql.InsertAPITokenParams{TenantID: p.TenantID, ID: t.ID, MemberID: p.MemberID, Name: t.Name,
			TokenHash: h[:], Scopes: t.Scopes, ExpiresAt: &t.ExpiresAt, Hint: t.Hint, MfaVerified: p.MFA && p.SessionID != "" && p.Impersonator == nil}); err != nil {
			return err
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "api_token.create", EntityType: "api_token", EntityID: t.ID,
			ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: ip},
			apiTokenCreatePayload{Scopes: t.Scopes, ExpiresAt: t.ExpiresAt})
	})
	if err != nil {
		return "", APIToken{}, err
	}
	return secret, t, nil
}

// ListTokens elenca i token del membro nel tenant attivo, i più recenti per primi.
func (s *Service) ListTokens(ctx context.Context, p *Principal) ([]APIToken, error) {
	var out []APIToken
	err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := authsql.New(tx).ListAPITokens(ctx, p.MemberID)
		if err != nil {
			return err
		}
		out = make([]APIToken, len(rows))
		for i, r := range rows {
			out[i] = APIToken{ID: r.ID, Name: r.Name, Hint: r.Hint, Scopes: r.Scopes, LastUsedAt: r.LastUsedAt, CreatedAt: r.CreatedAt}
			// La scadenza è obbligatoria alla creazione: un valore nullo non si dà.
			if r.ExpiresAt != nil {
				out[i].ExpiresAt = *r.ExpiresAt
			}
		}
		return nil
	})
	if out == nil {
		out = []APIToken{}
	}
	return out, err
}

// RevokeToken cancella un token del membro: smette di valere subito.
func (s *Service) RevokeToken(ctx context.Context, p *Principal, id string, ip netip.Addr) error {
	return s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		n, err := authsql.New(tx).DeleteAPIToken(ctx, authsql.DeleteAPITokenParams{ID: id, MemberID: p.MemberID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrTokenNotFound
		}
		return audit.Append(ctx, tx, audit.Event{Action: "api_token.revoke", EntityType: "api_token", EntityID: id,
			ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: ip})
	})
}

// AuthenticateToken risolve un token API in un Principal legato al tenant del token.
func (s *Service) AuthenticateToken(ctx context.Context, raw string) (*Principal, error) {
	if strings.HasPrefix(raw, PipelineKeyPrefix) && len(raw) <= 128 {
		return s.authenticatePipelineKey(ctx, raw)
	}
	if !strings.HasPrefix(raw, TokenPrefix) || len(raw) > 128 {
		return nil, ErrTokenInvalid
	}
	h := sha256.Sum256([]byte(raw))
	p := &Principal{AuthMethod: "token"}
	var (
		m      Membership
		scopes []string
	)
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		if err := resolveAPIGrant(ctx, tx, h[:], p, &m, &scopes); err != nil {
			return err
		}
		acc, err := authsql.New(tx).AccountEmailName(ctx, p.AccountID)
		p.Email, p.DisplayName = acc.Email, acc.DisplayName
		return err
	})
	if err != nil {
		return nil, err
	}
	// Un token non porta mai i poteri di amministratore di piattaforma, e vede solo il suo tenant.
	m.Status = "active" // api_token_use restituisce solo token di organizzazioni attive
	p.Tenants = []Membership{m}
	if err := s.loadTenant(ctx, p, m); err != nil {
		return nil, err
	}
	restrictTokenScopes(p, scopes)
	return p, nil
}

func resolveAPIGrant(ctx context.Context, tx pgx.Tx, hash []byte, p *Principal, m *Membership, scopes *[]string) error {
	row, err := authsql.New(tx).APITokenGrant(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTokenInvalid
	}
	// La funzione restituisce solo righe complete: i puntatori sono nulli solo se la riga manca.
	m.TenantID, p.TokenID, m.MemberID, p.AccountID = sqlval.Deref(row.TenantID), sqlval.Deref(row.TokenID), sqlval.Deref(row.MemberID), sqlval.Deref(row.AccountID)
	m.MemberType, m.Slug, m.Name, *scopes = sqlval.Deref(row.MemberType), sqlval.Deref(row.Slug), sqlval.Deref(row.Name), row.Scopes
	return err
}

func restrictTokenScopes(p *Principal, scopes []string) {
	if len(scopes) > 0 {
		eff := []string{}
		for _, sc := range scopes {
			if rbac.Has(p.Permissions, sc) {
				eff = append(eff, sc)
			}
		}
		// Un token limitato a process.admin porta anche requirements.admin, come il membro.
		p.Permissions = p.governance.Permissions(eff)
		// Anche sulle unità il token vale solo per i suoi scope.
		for perm := range p.UnitPermissions {
			if !slices.Contains(scopes, perm) {
				delete(p.UnitPermissions, perm)
				delete(p.UnitReach, perm)
			}
		}
	}
}
