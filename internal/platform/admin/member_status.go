package admin

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
	"regia/internal/platform/auth"
)

// Sospensione, riattivazione e ripristino dell'MFA di un membro.

// suspendPayload è il registro di una sospensione: chi l'ha decisa, che cosa è stato revocato e lo stato di partenza.
type suspendPayload struct {
	Source         string `json:"source"`
	TokensRevoked  int64  `json:"tokens_revoked"`
	SessionsClosed int64  `json:"sessions_closed"`
	From           string `json:"from"`
}

// Suspend sospende un membro: non entra più in questo tenant, i suoi token API sono
// revocati e le sue sessioni su questo tenant chiuse.
func (s *Service) Suspend(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	if id == a.MemberID {
		return ErrSelf
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		m, err := membersql.New(tx).MemberAccountForUpdate(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if m.Status != "active" && m.Status != "invited" {
			return conflict("member.not_active", "il membro non è attivo")
		}
		if err := a.canActOn(ctx, tx, id); err != nil {
			return err
		}
		payload, err := suspendMember(ctx, tx, id, m.AccountID, "admin")
		if err != nil {
			return err
		}
		payload.From = m.Status
		return a.audit(ctx, tx, "member.suspend", "member", id, payload)
	})
}

// suspendMember porta il membro nello stato sospeso (unico per interfaccia, OIDC e SCIM;
// source dice chi l'ha deciso), revoca token API e inviti e chiude le sessioni su questo
// tenant. Non lascia l'organizzazione senza amministratori.
func suspendMember(ctx context.Context, tx pgx.Tx, id string, accountID *string, source string) (suspendPayload, error) {
	q := membersql.New(tx)
	if err := q.SuspendMember(ctx, membersql.SuspendMemberParams{ID: id, Source: source}); err != nil {
		return suspendPayload{}, err
	}
	if err := ensureAdmin(ctx, tx); err != nil {
		return suspendPayload{}, err
	}
	tokens, err := q.DeleteMemberTokens(ctx, id)
	if err != nil {
		return suspendPayload{}, err
	}
	if err := q.RevokeMemberInvitations(ctx, id); err != nil {
		return suspendPayload{}, err
	}
	var closed int64
	if accountID != nil {
		if closed, err = closeSessions(ctx, tx, *accountID, false); err != nil {
			return suspendPayload{}, err
		}
	}
	return suspendPayload{Source: source, TokensRevoked: tokens, SessionsClosed: closed}, nil
}

// reactivatedPayload è il registro della riattivazione di un membro sospeso.
type reactivatedPayload struct {
	Source *string `json:"source"`
}

// mfaResetPayload è il registro del ripristino dell'MFA.
type mfaResetPayload struct {
	Account        string `json:"account"`
	SessionsClosed int64  `json:"sessions_closed"`
}

// Reactivate riattiva un membro sospeso.
func (s *Service) Reactivate(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		source, err := q.SuspendedMemberSource(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return conflict("member.not_suspended", "il membro non è sospeso")
			}
			return err
		}
		if err := a.canActOn(ctx, tx, id); err != nil {
			return err
		}
		if err := q.ReactivateMember(ctx, id); err != nil {
			return err
		}
		return a.audit(ctx, tx, "member.reactivate", "member", id, reactivatedPayload{Source: source})
	})
}

// ResetMFA toglie l'MFA a un account che appartiene solo a questo tenant e ne chiude le
// sessioni: al prossimo accesso la persona la riattiva (se la politica lo chiede, subito).
func (s *Service) ResetMFA(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		accountID, err := exclusiveAccount(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := a.canActOn(ctx, tx, id); err != nil {
			return err
		}
		if err := auth.ClearMFA(ctx, tx, accountID); err != nil {
			return err
		}
		closed, err := closeSessions(ctx, tx, accountID, true)
		if err != nil {
			return err
		}
		return a.audit(ctx, tx, "member.mfa_reset", "member", id, mfaResetPayload{Account: accountID, SessionsClosed: closed})
	})
}

// exclusiveAccount restituisce l'account del membro se vale solo in questo tenant.
func exclusiveAccount(ctx context.Context, tx pgx.Tx, memberID string) (string, error) {
	q := membersql.New(tx)
	accountID, err := q.MemberAccountID(ctx, memberID)
	if err != nil {
		return "", notFound(err)
	}
	if accountID == nil {
		return "", conflict("member.no_account", "il membro non ha un account")
	}
	sharing, err := q.AccountSharing(ctx, *accountID)
	if err != nil {
		return "", err
	}
	if sharing.Others > 0 || sharing.Platform {
		return "", ErrSharedAccount
	}
	return *accountID, nil
}
