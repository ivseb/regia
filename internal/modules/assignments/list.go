package assignments

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/sqlval"
)

const listSQL = `select ra.id::text, r.id::text, r.name,
	case when ra.member_id is not null then 'member' when ra.group_id is not null then 'group' else 'unit' end,
	coalesce(ra.member_id, ra.group_id, ra.holder_unit_id)::text,
	coalesce(m.display_name, g.name, hu.name, ''),
	ra.unit_id::text, coalesce(u.name, ''), not ra.include_sub, ra.valid_from, ra.expires_at, ra.origin, coalesce(ra.reason, ''),
	assignment_active(ra.valid_from, ra.expires_at),
	ra.unit_id is not null and assignment_active(ra.valid_from, ra.expires_at) and ra.origin <> 'idp_rule'
	  and not r.permissions && ` + adminPermsSQL + ` and 'unit' = any(r.scopes)
	  and ($2 or (r.delegable and ra.unit_id in (select managed_org_units($3::uuid)))),
	to_char(ra.confirm_by, 'YYYY-MM-DD'),
	ra.confirm_by is not null and assignment_active(ra.valid_from, ra.expires_at)
	  and ($2 or ra.unit_id in (select managed_org_units($3::uuid))
	    or exists (select from unit_members um where um.member_id = ra.member_id and um.is_primary
	      and um.unit_id in (select managed_org_units($3::uuid))))
	from role_assignments ra
	join roles r on r.id = ra.role_id
	left join members m on m.id = ra.member_id
	left join groups g on g.id = ra.group_id
	left join org_units hu on hu.id = ra.holder_unit_id
	left join org_units u on u.id = ra.unit_id
	where ra.space_id is null and ra.element_id is null and ra.discovery_id is null and ra.config_kind is null `

func list(ctx context.Context, tx pgx.Tx, a engine.Actor, where string, arg string) ([]Assignment, error) {
	rows, err := tx.Query(ctx, listSQL+where+` order by assignment_active(ra.valid_from, ra.expires_at) desc, r.name, ra.valid_from desc`,
		arg, engine.ActsAsAdmin(a), sqlval.Nullable(a.MemberID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Assignment{}
	for rows.Next() {
		var x Assignment
		if err := rows.Scan(&x.ID, &x.RoleID, &x.RoleName, &x.HolderKind, &x.HolderID, &x.HolderName, &x.UnitID, &x.UnitName,
			&x.OnlyThisUnit, &x.From, &x.Until, &x.Origin, &x.Reason, &x.Active, &x.CanRevoke, &x.ConfirmBy, &x.CanConfirm); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// canSee: la mappa degli incarichi è per chi lavora nell'organizzazione e per il responsabile
// dell'unità (gli esterni e i richiedenti non la leggono).
func canSee(a engine.Actor) bool { return engine.ActsAsAdmin(a) || a.HasSomewhere("element.read") }

// ForUnit elenca gli incarichi dati sull'unità, anche chiusi.
func ForUnit(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string) ([]Assignment, error) {
	if !engine.IsUUID(unitID) {
		return nil, engine.ErrNotFound
	}
	if !canSee(a) {
		var managed bool
		if err := tx.QueryRow(ctx, `select $1::uuid in (select managed_org_units($2::uuid))`, unitID, sqlval.Nullable(a.MemberID)).Scan(&managed); err != nil {
			return nil, err
		}
		if !managed {
			return nil, engine.ErrForbidden
		}
	}
	return list(ctx, tx, a, `and ra.unit_id = $1::uuid`, unitID)
}

// ForMember elenca gli incarichi della persona sull'organizzazione e sulle unità, diretti o tramite
// i suoi gruppi e le sue unità.
func ForMember(ctx context.Context, tx pgx.Tx, a engine.Actor, memberID string) ([]Assignment, error) {
	if !engine.IsUUID(memberID) {
		return nil, engine.ErrNotFound
	}
	if !canSee(a) && memberID != a.MemberID {
		return nil, engine.ErrForbidden
	}
	return list(ctx, tx, a, `and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, $1::uuid)
		or (ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids($1::uuid))))`, memberID)
}

// RoleOption è un ruolo che l'attore può assegnare sull'unità.
type RoleOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Delegable   bool   `json:"delegable"`
}

// AssignableRoles: chi amministra vede ogni ruolo assegnabile su un'unità; il responsabile i soli
// delegabili, e solo nel suo sottoalbero.
func AssignableRoles(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string) ([]RoleOption, error) {
	rows, err := tx.Query(ctx, `select r.id::text, r.name, coalesce(r.description, ''), r.delegable from roles r
		where 'unit' = any(r.scopes) and not r.permissions && `+adminPermsSQL+`
		and ($2 or (r.delegable and $1::uuid in (select managed_org_units($3::uuid))))
		order by r.name`, unitID, engine.ActsAsAdmin(a), sqlval.Nullable(a.MemberID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoleOption{}
	for rows.Next() {
		var x RoleOption
		if err := rows.Scan(&x.ID, &x.Name, &x.Description, &x.Delegable); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ManagesUnits dice se la persona guida almeno un'unità non archiviata.
func ManagesUnits(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select from org_units where manager_id = $1 and not archived)`, memberID).Scan(&ok)
	return ok, err
}
