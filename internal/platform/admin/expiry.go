package admin

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
)

// Scadenze degli accessi (migrazione 0140, docs/development/access-review.md).
//   - Il membro: access_until, già applicata al login e a ogni richiesta (account_memberships).
//   - Un ruolo dato (a una persona o a un gruppo): role_assignments.expires_at.
//   - Un'appartenenza manuale a un gruppo: group_members.expires_at. Nei gruppi governati
//     dall'IdP no: l'appartenenza la decide l'IdP.
//
// Ruoli e appartenenze scaduti li toglie il giro periodico della revisione degli accessi
// (internal/modules/access). Per impostare una scadenza servono gli stessi permessi che servono
// per dare quell'accesso, e deve restare almeno un amministratore attivo senza scadenza.

// maxExpiry: una scadenza oltre i cinque anni è quasi certamente un errore di battitura.
const maxExpiry = 5 * 365 * 24 * time.Hour

// ErrNoLastingAdmin: con la scadenza nessun amministratore attivo resterebbe senza scadenza.
var ErrNoLastingAdmin = &Error{Status: 409, Code: "admin.no_lasting_admin",
	Msg: "operazione non consentita: deve restare almeno un amministratore attivo senza scadenza"}

func checkExpiry(field string, at time.Time) error {
	now := time.Now()
	if !at.After(now) {
		return &Error{Status: 422, Code: "validation.access.expiry_past", Field: field, Msg: "la scadenza deve essere nel futuro"}
	}
	if at.After(now.Add(maxExpiry)) {
		return &Error{Status: 422, Code: "validation.access.expiry_too_far", Field: field, Msg: "la scadenza può essere al massimo fra cinque anni"}
	}
	return nil
}

// ensureLastingAdmin: almeno un amministratore attivo con un account e senza alcuna scadenza
// (né del membro, né del ruolo, né di un'appartenenza a un gruppo, per prudenza tutte).
func ensureLastingAdmin(ctx context.Context, tx pgx.Tx) error {
	n, err := membersql.New(tx).CountLastingAdmins(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoLastingAdmin
	}
	return nil
}

// setBy è chi imposta una scadenza: nessuno se la scadenza si toglie.
func setBy(a Actor, at *time.Time) *string {
	if at == nil {
		return nil
	}
	return optionalTrim(a.MemberID)
}

// memberExpiryPayload è il registro dell'impostazione della scadenza di un membro.
type memberExpiryPayload struct {
	AccessUntil *time.Time `json:"access_until"`
}

// assignmentExpiryPayload è il registro della scadenza di un ruolo dato.
type assignmentExpiryPayload struct {
	Assignment string     `json:"assignment"`
	Member     *string    `json:"member"`
	Group      *string    `json:"group"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

// groupMemberExpiryPayload è il registro della scadenza di un'appartenenza a un gruppo.
type groupMemberExpiryPayload struct {
	Member    string     `json:"member"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// SetMemberExpiry imposta (at) o toglie (nil) la scadenza dell'accesso del membro.
func (s *Service) SetMemberExpiry(ctx context.Context, a Actor, memberID string, at *time.Time) error {
	if !ValidID(memberID) {
		return ErrNotFound
	}
	if at != nil {
		if err := checkExpiry("access_until", *at); err != nil {
			return err
		}
		if memberID == a.MemberID {
			return &Error{Status: 409, Code: "access.expiry_self", Msg: "non puoi mettere una scadenza al tuo accesso"}
		}
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		if _, err := q.MemberForExpiry(ctx, memberID); err != nil {
			return notFound(err)
		}
		if err := a.canActOn(ctx, tx, memberID); err != nil {
			return err
		}
		if err := q.SetMemberAccessUntil(ctx, membersql.SetMemberAccessUntilParams{ID: memberID, AccessUntil: at, SetBy: setBy(a, at)}); err != nil {
			return err
		}
		if at != nil {
			if err := ensureLastingAdmin(ctx, tx); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, "member.expiry", "member", memberID, memberExpiryPayload{AccessUntil: at})
	})
}

// SetAssignmentExpiry imposta o toglie la scadenza di un ruolo dato (di tenant).
func (s *Service) SetAssignmentExpiry(ctx context.Context, a Actor, assignmentID string, at *time.Time) error {
	if !ValidID(assignmentID) {
		return ErrNotFound
	}
	if at != nil {
		if err := checkExpiry("expires_at", *at); err != nil {
			return err
		}
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		ra, err := q.AssignmentForExpiry(ctx, assignmentID)
		if err != nil {
			return notFound(err)
		}
		if err := a.canGrant(ctx, tx, ra.Permissions); err != nil {
			return err
		}
		if err := roleExpiryRule(optionalDays(ra.ExpiryMaxDays), at); err != nil {
			return err
		}
		if err := q.SetAssignmentExpiresAt(ctx, membersql.SetAssignmentExpiresAtParams{ID: assignmentID, ExpiresAt: at, SetBy: setBy(a, at)}); err != nil {
			return err
		}
		if at != nil {
			if err := ensureLastingAdmin(ctx, tx); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, "role.expiry", "role", ra.RoleID, assignmentExpiryPayload{
			Assignment: assignmentID, Member: ra.MemberID, Group: ra.GroupID, ExpiresAt: at})
	})
}

// SetGroupMemberExpiry imposta o toglie la scadenza di un'appartenenza manuale a un gruppo.
func (s *Service) SetGroupMemberExpiry(ctx context.Context, a Actor, groupID, memberID string, at *time.Time) error {
	if !ValidID(groupID) || !ValidID(memberID) {
		return ErrNotFound
	}
	if at != nil {
		if err := checkExpiry("expires_at", *at); err != nil {
			return err
		}
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		system, err := q.GroupIsSystem(ctx, groupID)
		if err != nil {
			return notFound(err)
		}
		if system {
			return conflict("group.system", "«Tutti i membri» comprende ogni membro: la scadenza si mette al membro")
		}
		if err := checkNotIdPManaged(ctx, tx, []string{groupID}); err != nil {
			return err
		}
		if err := a.canGrantGroups(ctx, tx, []string{groupID}); err != nil {
			return err
		}
		n, err := q.SetGroupMemberExpiresAt(ctx, membersql.SetGroupMemberExpiresAtParams{GroupID: groupID, MemberID: memberID, ExpiresAt: at, SetBy: setBy(a, at)})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		if at != nil {
			if err := ensureLastingAdmin(ctx, tx); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, "group.member_expiry", "group", groupID, groupMemberExpiryPayload{Member: memberID, ExpiresAt: at})
	})
}

// Expiring è un accesso con una scadenza, per l'elenco «In scadenza».
type Expiring struct {
	Kind        string    `json:"kind"` // member | role | group
	MemberID    *string   `json:"member_id"`
	MemberName  string    `json:"member_name"`
	GroupID     *string   `json:"group_id"`
	GroupName   string    `json:"group_name"`
	RoleID      *string   `json:"role_id"`
	RoleName    string    `json:"role_name"`
	ExpiresAt   time.Time `json:"expires_at"`
	SetByName   string    `json:"set_by_name"`
	Assignment  *string   `json:"assignment_id"`
	PastExpired bool      `json:"expired"`
}

// ListExpiring elenca gli accessi con una scadenza nei prossimi days giorni (e quelli del membro
// già scaduti, che restano finché qualcuno non toglie la scadenza o il membro).
func (s *Service) ListExpiring(ctx context.Context, tenantID string, days int) ([]Expiring, error) {
	if days <= 0 || days > 3650 {
		days = 3650
	}
	out := []Expiring{}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := membersql.New(tx).ListExpiring(ctx, int32(days))
		if err != nil {
			return err
		}
		now := time.Now()
		for _, r := range rows {
			e := Expiring{Kind: r.Kind, MemberID: r.MemberID, MemberName: r.MemberName, GroupID: r.GroupID, GroupName: r.GroupName,
				RoleID: r.RoleID, RoleName: r.RoleName, ExpiresAt: timeOrZero(r.ExpiresAt), SetByName: r.SetByName, Assignment: r.AssignmentID}
			e.PastExpired = !e.ExpiresAt.After(now)
			out = append(out, e)
		}
		return nil
	})
	return out, err
}

// IsAdminError dice se err è un errore dell'amministrazione e ne restituisce il codice.
func IsAdminError(err error) (*Error, bool) {
	var ae *Error
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}
