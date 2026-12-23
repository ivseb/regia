package auth

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

// WithTokenWriteCheck ripete i controlli nella transazione che userà i permessi.
// Durante la ricezione del corpo il token può scadere o il membro perdere un ruolo.
// Rimane nel contesto solo l'impronta, mai il segreto.
func WithTokenWriteCheck(ctx context.Context, p *Principal, raw string) context.Context {
	hash := hashSecret(raw)
	return db.WithWriteCheck(ctx, func(ctx context.Context, tx pgx.Tx, tenantID string) error {
		if tenantID != p.TenantID {
			return ErrTokenInvalid
		}
		return recheckToken(ctx, tx, p, hash)
	})
}

func recheckToken(ctx context.Context, tx pgx.Tx, p *Principal, hash []byte) error {
	if p.AuthMethod == methodPipelineKey {
		return recheckPipelineKey(ctx, tx, p, hash)
	}
	current := &Principal{AuthMethod: p.AuthMethod}
	m := Membership{TenantID: p.TenantID, Status: "active"}
	var scopes []string
	var readOnly bool
	switch p.AuthMethod {
	case "token":
		if err := resolveAPIGrant(ctx, tx, hash, current, &m, &scopes); err != nil {
			return err
		}
	case "oauth":
		if err := resolveOAuthGrant(ctx, tx, hash, current, &m, &readOnly); err != nil {
			return err
		}
	default:
		return ErrTokenInvalid
	}
	if !sameToken(p, current, m) {
		return ErrTokenInvalid
	}
	if err := loadTenantPermissions(ctx, tx, current, m); err != nil {
		return err
	}
	restrictTokenScopes(current, scopes)
	if readOnly {
		restrictOAuthReadOnly(current)
	}
	if !containsAll(current.Permissions, p.Permissions) || !coversUnits(current.UnitPermissions, p.UnitPermissions) || !coversUnits(current.UnitReach, p.UnitReach) {
		return ErrTokenInvalid
	}
	return nil
}

// Un permesso aggiunto dopo l'autenticazione non entra nella richiesta corrente.
func containsAll(current, before []string) bool {
	for _, value := range before {
		if !slices.Contains(current, value) {
			return false
		}
	}
	return true
}

func coversUnits(current, before map[string][]string) bool {
	for perm, units := range before {
		if !containsAll(current[perm], units) {
			return false
		}
	}
	return true
}

func sameToken(p, current *Principal, m Membership) bool {
	return p.TokenID == current.TokenID && p.AccountID == current.AccountID && p.TenantID == m.TenantID && p.MemberID == m.MemberID &&
		p.MemberType == m.MemberType && p.OAuthClientID == current.OAuthClientID && p.OAuthAudience == current.OAuthAudience
}
