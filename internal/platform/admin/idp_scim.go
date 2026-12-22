package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/idpsql"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------

// SCIMTokenPrefix distingue i token SCIM dai token API personali (myt_).
const SCIMTokenPrefix = "scim_"

// CreateSCIMToken crea un token SCIM e lo restituisce una volta sola.
func (s *Service) CreateSCIMToken(ctx context.Context, a Actor, name string) (string, *SCIMToken, error) {
	name = cleanName(name, 80)
	if name == "" {
		name = "SCIM"
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	secret := SCIMTokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(secret))
	t := &SCIMToken{ID: db.NewID(), Name: name, Hint: secret[:len(SCIMTokenPrefix)+4], CreatedAt: time.Now()}
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		n, err := q.CountActiveSCIMTokens(ctx)
		if err != nil {
			return err
		}
		if n >= 5 {
			return conflict("scim.too_many_tokens", "al massimo 5 token SCIM attivi: revocane uno")
		}
		if err := q.InsertSCIMToken(ctx, idpsql.InsertSCIMTokenParams{ID: t.ID, Name: t.Name, TokenHash: h[:], Hint: t.Hint, CreatedBy: optionalTrim(a.MemberID)}); err != nil {
			return err
		}
		return a.audit(ctx, tx, "scim.token.create", "scim_token", t.ID, nil)
	})
	if err != nil {
		return "", nil, err
	}
	return secret, t, nil
}

// RevokeSCIMToken revoca un token SCIM.
func (s *Service) RevokeSCIMToken(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		n, err := idpsql.New(tx).RevokeSCIMToken(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return a.audit(ctx, tx, "scim.token.revoke", "scim_token", id, nil)
	})
}

// ErrSCIMToken: token SCIM sconosciuto, revocato o di un'organizzazione non attiva.
var ErrSCIMToken = errors.New("token SCIM non valido o revocato")

// SCIMAuth risolve un token SCIM: restituisce tenant e token.
func (s *Service) SCIMAuth(ctx context.Context, secret string) (tenantID, tokenID string, err error) {
	if !strings.HasPrefix(secret, SCIMTokenPrefix) || len(secret) > 100 {
		return "", "", ErrSCIMToken
	}
	h := sha256.Sum256([]byte(secret))
	err = s.db.Global(ctx, func(tx pgx.Tx) error {
		r, err := idpsql.New(tx).SCIMTokenUse(ctx, h[:])
		tenantID, tokenID = r.TenantID, r.TokenID
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrSCIMToken
	}
	return tenantID, tokenID, err
}
