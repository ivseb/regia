package admin

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/platform/sqlval"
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
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from members m
		where m.status = 'active' and m.account_id is not null and m.access_until is null
		  and exists (
			select 1 from role_assignments ra
			join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ra.expires_at is null
			  and r.permissions && array['*', 'tenant.admin']
			  and (ra.member_id = m.id
			       or ra.group_id in (select member_groups(m.id))
			          and not exists (select 1 from group_members x where x.member_id = m.id and x.expires_at is not null)))`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNoLastingAdmin
	}
	return nil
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
		var status string
		if err := tx.QueryRow(ctx, "select status from members where id = $1 and status <> 'anonymized' for update", memberID).Scan(&status); err != nil {
			return notFound(err)
		}
		if err := a.canActOn(ctx, tx, memberID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update members set access_until = $2, access_until_set_by = case when $2::timestamptz is null then null else $3::uuid end,
			access_until_reminded_at = null, updated_at = now() where id = $1`, memberID, at, sqlval.NullableTrim(a.MemberID)); err != nil {
			return err
		}
		if at != nil {
			if err := ensureLastingAdmin(ctx, tx); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, "member.expiry", "member", memberID, map[string]any{"access_until": at})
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
		var roleID string
		var memberID, groupID *string
		var perms []string
		var maxDays *int
		if err := tx.QueryRow(ctx, `select ra.role_id, ra.member_id, ra.group_id, r.permissions, r.expiry_max_days from role_assignments ra
			join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id where ra.id = $1 and ra.space_id is null and ra.element_id is null and ra.discovery_id is null and ra.config_kind is null for update of ra`, assignmentID).
			Scan(&roleID, &memberID, &groupID, &perms, &maxDays); err != nil {
			return notFound(err)
		}
		if err := a.canGrant(ctx, tx, perms); err != nil {
			return err
		}
		if err := roleExpiryRule(maxDays, at); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update role_assignments set expires_at = $2, expiry_set_by = case when $2::timestamptz is null then null else $3::uuid end,
			expiry_reminded_at = null where id = $1`, assignmentID, at, sqlval.NullableTrim(a.MemberID)); err != nil {
			return err
		}
		if at != nil {
			if err := ensureLastingAdmin(ctx, tx); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, "role.expiry", "role", roleID, map[string]any{"assignment": assignmentID, "member": memberID, "group": groupID, "expires_at": at})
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
		var system bool
		if err := tx.QueryRow(ctx, "select system_kind is not null from groups where id = $1", groupID).Scan(&system); err != nil {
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
		tag, err := tx.Exec(ctx, `update group_members set expires_at = $3, expiry_set_by = case when $3::timestamptz is null then null else $4::uuid end,
			expiry_reminded_at = null where group_id = $1 and member_id = $2`, groupID, memberID, at, sqlval.NullableTrim(a.MemberID))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if at != nil {
			if err := ensureLastingAdmin(ctx, tx); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, "group.member_expiry", "group", groupID, map[string]any{"member": memberID, "expires_at": at})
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
		rows, err := tx.Query(ctx, `
			select 'member', m.id, m.display_name, null::uuid, '', null::uuid, '', m.access_until, coalesce(sb.display_name, ''), null::uuid
			from members m left join members sb on sb.tenant_id = m.tenant_id and sb.id = m.access_until_set_by
			where m.access_until is not null and m.status in ('active', 'invited') and m.access_until < now() + make_interval(days => $1)
			union all
			select 'role', m.id, coalesce(m.display_name, ''), g.id, coalesce(g.name, ''), r.id, r.name, ra.expires_at, coalesce(sb.display_name, ''), ra.id
			from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
			left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
			left join members sb on sb.tenant_id = ra.tenant_id and sb.id = ra.expiry_set_by
			where ra.element_id is null and ra.discovery_id is null and ra.config_kind is null and ra.expires_at is not null and ra.expires_at < now() + make_interval(days => $1)
			union all
			select 'group', m.id, m.display_name, g.id, g.name, null::uuid, '', gm.expires_at, coalesce(sb.display_name, ''), null::uuid
			from group_members gm join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
			join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
			left join members sb on sb.tenant_id = gm.tenant_id and sb.id = gm.expiry_set_by
			where gm.expires_at is not null and gm.expires_at < now() + make_interval(days => $1)
			order by 8 limit 1000`, days)
		if err != nil {
			return err
		}
		now := time.Now()
		var e Expiring
		_, err = pgx.ForEachRow(rows, []any{&e.Kind, &e.MemberID, &e.MemberName, &e.GroupID, &e.GroupName, &e.RoleID, &e.RoleName,
			&e.ExpiresAt, &e.SetByName, &e.Assignment}, func() error {
			e.PastExpired = !e.ExpiresAt.After(now)
			out = append(out, e)
			return nil
		})
		return err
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
