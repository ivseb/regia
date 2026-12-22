package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Link monouso a scadenza per gli inviti e per scegliere o reimpostare la password.
// Il token (32 byte casuali) si mostra una volta, all'amministratore che lo consegna
// (o parte per email se c'è un server SMTP); nel database c'è solo lo sha256.

// ErrLinkInvalid: il link di invito o di ripristino è sbagliato, scaduto o già usato; non distingue i casi per non dare indizi (404).
var ErrLinkInvalid = &Error{Status: 404, Code: "link.invalid", Msg: "il link non è valido, è scaduto o è già stato usato"}

func newLinkToken() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	t := base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(t))
	return t, h[:], nil
}

func hashLink(token string) ([]byte, bool) {
	if len(token) < 20 || len(token) > 100 {
		return nil, false
	}
	h := sha256.Sum256([]byte(token))
	return h[:], true
}

func (s *Service) newInvitation(ctx context.Context, tx pgx.Tx, a Actor, memberID string, newAccount bool) (*Link, error) {
	token, h, err := newLinkToken()
	if err != nil {
		return nil, err
	}
	l := &Link{Kind: "invite", Token: token, ExpiresAt: time.Now().Add(s.opts.InviteTTL).Truncate(time.Second)}
	q := membersql.New(tx)
	if err := q.RevokeMemberInvitations(ctx, memberID); err != nil {
		return nil, err
	}
	err = q.InsertInvitation(ctx, membersql.InsertInvitationParams{ID: db.NewID(), MemberID: memberID, TokenHash: h,
		NewAccount: newAccount, CreatedBy: optionalTrim(a.MemberID), ExpiresAt: l.ExpiresAt})
	return l, err
}

func (s *Service) newReset(ctx context.Context, tx pgx.Tx, a Actor, accountID string) (*Link, error) {
	token, h, err := newLinkToken()
	if err != nil {
		return nil, err
	}
	l := &Link{Kind: "password", Token: token, ExpiresAt: time.Now().Add(s.opts.ResetTTL).Truncate(time.Second)}
	// Un link nuovo annulla i precedenti dello stesso account.
	q := membersql.New(tx)
	if err := q.ExpirePasswordResets(ctx, accountID); err != nil {
		return nil, err
	}
	err = q.InsertPasswordReset(ctx, membersql.InsertPasswordResetParams{ID: db.NewID(), AccountID: accountID, TokenHash: h,
		IssuedBy: optionalTrim(a.MemberID), ExpiresAt: l.ExpiresAt})
	return l, err
}

// ResendInvitation emette un nuovo link per un membro ancora invitato (il vecchio non vale più).
func (s *Service) ResendInvitation(ctx context.Context, a Actor, memberID string) (*Link, error) {
	if !ValidID(memberID) {
		return nil, ErrNotFound
	}
	var l *Link
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		state, err := membersql.New(tx).MemberInvitationState(ctx, memberID)
		if err != nil {
			return notFound(err)
		}
		if state.Status != "invited" {
			return conflict("member.not_invited", "il membro ha già accettato l'invito")
		}
		if err := a.canActOn(ctx, tx, memberID); err != nil {
			return err
		}
		if l, err = s.newInvitation(ctx, tx, a, memberID, state.NewAccount); err != nil {
			return err
		}
		return a.audit(ctx, tx, "member.invitation_renew", "member", memberID, nil)
	})
	return l, err
}

// PasswordLink emette un link per scegliere una nuova password, solo per account che
// valgono soltanto in questo tenant e non in modalità solo SSO.
func (s *Service) PasswordLink(ctx context.Context, a Actor, memberID string) (*Link, error) {
	if !ValidID(memberID) {
		return nil, ErrNotFound
	}
	if s.opts.PasswordOff() {
		return nil, conflict("auth.password_disabled", "l'accesso con password è disattivato: si entra solo con l'SSO")
	}
	var l *Link
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		accountID, err := exclusiveAccount(ctx, tx, memberID)
		if err != nil {
			return err
		}
		if err := a.canActOn(ctx, tx, memberID); err != nil {
			return err
		}
		if l, err = s.newReset(ctx, tx, a, accountID); err != nil {
			return err
		}
		return a.audit(ctx, tx, "member.password_link", "member", memberID, passwordLinkPayload{Account: accountID, ExpiresAt: l.ExpiresAt})
	})
	return l, err
}

// passwordLinkPayload è il registro dell'emissione di un link per la password.
type passwordLinkPayload struct {
	Account   string    `json:"account"`
	ExpiresAt time.Time `json:"expires_at"`
}

// invitationAcceptedPayload è il registro dell'accettazione di un invito.
type invitationAcceptedPayload struct {
	NewAccount  bool `json:"new_account"`
	PasswordSet bool `json:"password_set,omitempty"`
}

// passwordResetPayload è il registro della reimpostazione di una password.
type passwordResetPayload struct {
	Link           string `json:"link"`
	SessionsClosed int64  `json:"sessions_closed"`
}

// InviteInfo è ciò che la pagina pubblica dell'invito mostra prima di accettare.
type InviteInfo struct {
	Tenant        string    `json:"tenant"`
	DisplayName   string    `json:"display_name"`
	Email         string    `json:"email"`
	NeedsPassword bool      `json:"needs_password"`
	SSOOnly       bool      `json:"sso_only"`
	ExpiresAt     time.Time `json:"expires_at"`
}

func (s *Service) invitationTenant(ctx context.Context, token string) (string, []byte, error) {
	h, ok := hashLink(token)
	if !ok {
		return "", nil, ErrLinkInvalid
	}
	var tenantID *string
	if err := s.db.Global(ctx, func(tx pgx.Tx) (err error) {
		tenantID, err = membersql.New(tx).InvitationTenant(ctx, h)
		return err
	}); err != nil {
		return "", nil, err
	}
	if tenantID == nil {
		return "", nil, ErrLinkInvalid
	}
	return *tenantID, h, nil
}

// Invitation legge un invito valido.
func (s *Service) Invitation(ctx context.Context, token string) (*InviteInfo, error) {
	tenantID, h, err := s.invitationTenant(ctx, token)
	if err != nil {
		return nil, err
	}
	out := &InviteInfo{SSOOnly: s.opts.PasswordOff()}
	err = s.read(ctx, tenantID, func(tx pgx.Tx) error {
		r, err := membersql.New(tx).InvitationInfo(ctx, h)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLinkInvalid
		}
		out.Tenant, out.DisplayName, out.Email, out.ExpiresAt = r.Name, r.DisplayName, r.Email, r.ExpiresAt
		out.NeedsPassword = r.NewAccount && !r.HasPassword && !out.SSOOnly
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AcceptInvitation attiva l'appartenenza. Per un account nato con l'invito si scelgono
// anche nome e password (salvo modalità solo SSO). Non apre una sessione: poi si accede.
func (s *Service) AcceptInvitation(ctx context.Context, token, name, password string, ip netip.Addr) error {
	tenantID, h, err := s.invitationTenant(ctx, token)
	if err != nil {
		return err
	}
	return s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		inv, err := q.InvitationForAccept(ctx, h)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLinkInvalid
		}
		if err != nil {
			return err
		}
		payload := invitationAcceptedPayload{NewAccount: inv.NewAccount}
		if inv.NewAccount && !inv.HasPassword {
			if payload.PasswordSet, err = s.chooseNameAndPassword(ctx, q, inv, name, password); err != nil {
				return err
			}
		}
		if err := q.ActivateMember(ctx, inv.MemberID); err != nil {
			return err
		}
		if err := q.AcceptInvitation(ctx, inv.ID); err != nil {
			return err
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "member.invitation_accept", EntityType: "member", EntityID: inv.MemberID,
			ActorAccountID: inv.AccountID, ActorMemberID: inv.MemberID, IP: ip}, payload)
	})
}

// chooseNameAndPassword salva il nome e la password scelti da chi accetta l'invito di un account nuovo; dice se
// la password è stata impostata.
func (s *Service) chooseNameAndPassword(ctx context.Context, q *membersql.Queries, inv membersql.InvitationForAcceptRow, name, password string) (bool, error) {
	if n := cleanName(name, 120); n != "" {
		if err := q.SetAccountDisplayName(ctx, membersql.SetAccountDisplayNameParams{ID: inv.AccountID, DisplayName: n}); err != nil {
			return false, err
		}
		if err := q.SetMemberDisplayName(ctx, membersql.SetMemberDisplayNameParams{ID: inv.MemberID, DisplayName: n}); err != nil {
			return false, err
		}
	}
	if s.opts.PasswordOff() {
		return false, nil
	}
	if err := auth.ValidatePassword(password); err != nil {
		return false, invalid("password", err.Error())
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return false, err
	}
	if err := q.SetAccountPasswordHash(ctx, membersql.SetAccountPasswordHashParams{ID: inv.AccountID, PasswordHash: hash}); err != nil {
		return false, err
	}
	return true, nil
}

// ResetInfo legge un link di reimpostazione valido (per la pagina pubblica).
func (s *Service) ResetInfo(ctx context.Context, token string) (email string, expires time.Time, err error) {
	h, ok := hashLink(token)
	if !ok {
		return "", time.Time{}, ErrLinkInvalid
	}
	err = s.db.Global(ctx, func(tx pgx.Tx) error {
		r, err := membersql.New(tx).PasswordResetInfo(ctx, h)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLinkInvalid
		}
		email, expires = r.Email, r.ExpiresAt
		return err
	})
	return email, expires, err
}

// ResetPassword imposta la nuova password e chiude tutte le sessioni dell'account.
// L'MFA, se attiva, resta: la password da sola non basta comunque ad entrare.
func (s *Service) ResetPassword(ctx context.Context, token, password string, ip netip.Addr) error {
	h, ok := hashLink(token)
	if !ok {
		return ErrLinkInvalid
	}
	if s.opts.PasswordOff() {
		return conflict("auth.password_disabled", "l'accesso con password è disattivato: si entra solo con l'SSO")
	}
	if err := auth.ValidatePassword(password); err != nil {
		return invalid("password", err.Error())
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	return s.db.Global(ctx, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		used, err := q.UsePasswordReset(ctx, h)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLinkInvalid
		}
		if err != nil {
			return err
		}
		if err := q.SetAccountPasswordHash(ctx, membersql.SetAccountPasswordHashParams{ID: used.AccountID, PasswordHash: hash}); err != nil {
			return err
		}
		closed, err := q.CloseAllSessions(ctx, used.AccountID)
		if err != nil {
			return err
		}
		if err := q.DeleteMFAChallenges(ctx, used.AccountID); err != nil {
			return err
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "auth.password_reset", EntityType: "account", EntityID: used.AccountID,
			ActorAccountID: used.AccountID, IP: ip}, passwordResetPayload{Link: used.ID, SessionsClosed: closed})
	})
}
