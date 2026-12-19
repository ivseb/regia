package identityrules

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
)

// confirmDays: i giorni che hanno i responsabili per confermare un incarico manuale legato alla
// vecchia unità di chi si è spostato.
const confirmDays = 30

const activeSQL = `ra.revoked_at is null and (ra.expires_at is null or ra.expires_at > now())
	and ra.element_id is null and ra.space_id is null and ra.discovery_id is null and ra.config_kind is null`

// markMoved dà una scadenza di conferma agli incarichi manuali della persona che valgono nel
// sottoalbero della vecchia unità e non in quello della nuova, e avvisa i due responsabili.
// Gli incarichi da regola non servono: seguono la persona da soli.
func markMoved(ctx context.Context, tx pgx.Tx, memberID, from, to string) error {
	rows, err := tx.Query(ctx, `with recursive old_t(id) as (
		select $2::uuid union select o.id from org_units o join old_t on o.parent_id = old_t.id
	), new_t(id) as (
		select $3::uuid union select o.id from org_units o join new_t on o.parent_id = new_t.id
	) update role_assignments ra set confirm_by = current_date + $4::int
		where ra.member_id = $1 and ra.origin in ('manual', 'manager') and ra.confirm_by is null and `+activeSQL+`
		and ra.unit_id in (select id from old_t) and ra.unit_id not in (select id from new_t)
		returning ra.id::text`, memberID, from, to, confirmDays)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(ids) == 0 {
		return err
	}
	for _, id := range ids {
		if err := record(ctx, tx, engine.Actor{}, "assignment.confirm_pending", "role_assignment", id,
			map[string]any{"member_id": memberID, "from": from, "to": to}); err != nil {
			return err
		}
	}
	var name, fromName, toName, at string
	var managers []string
	if err := tx.QueryRow(ctx, `select m.display_name, f.name, t.name, to_char(current_date + $4::int, 'YYYY-MM-DD'),
		array(select x from unnest(array[f.manager_id, t.manager_id]) x where x is not null and x <> $1)::text[]
		from members m, org_units f, org_units t where m.id = $1 and f.id = $2 and t.id = $3`,
		memberID, from, to, confirmDays).Scan(&name, &fromName, &toName, &at, &managers); err != nil {
		return err
	}
	_, err = notify.EmitDirect(ctx, tx, notify.KindAccess, managers, map[string]any{"event": "assignment_confirm",
		"member": name, "member_id": memberID, "from_unit": fromName, "to_unit": toName, "count": len(ids), "at": at})
	return err
}

// Confirm toglie la scadenza di conferma: l'incarico resta. Lo fa chi amministra, il responsabile
// dell'unità dell'incarico o quello della nuova unità principale della persona.
func Confirm(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	var unitID, memberID string
	var allowed bool
	err := tx.QueryRow(ctx, `select ra.unit_id::text, ra.member_id::text,
		$2 or ra.unit_id in (select managed_org_units(nullif($3, '')::uuid))
		or exists (select from unit_members um where um.member_id = ra.member_id and um.is_primary
		  and um.unit_id in (select managed_org_units(nullif($3, '')::uuid)))
		from role_assignments ra where ra.id = $1 and ra.confirm_by is not null and `+activeSQL+` for update`,
		id, engine.ActsAsAdmin(a), a.MemberID).Scan(&unitID, &memberID, &allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !allowed {
		return engine.ErrForbidden
	}
	if _, err := tx.Exec(ctx, `update role_assignments set confirm_by = null where id = $1`, id); err != nil {
		return err
	}
	return record(ctx, tx, a, "assignment.confirm", "role_assignment", id, map[string]any{"unit_id": unitID, "member_id": memberID})
}

// Lapse revoca gli incarichi che nessuno ha confermato entro la data, e avvisa il responsabile
// dell'unità e la persona. Lo chiama il giro periodico.
func Lapse(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx, `select ra.id::text, ra.member_id::text, ra.unit_id::text, m.display_name, u.name, r.name,
		array(select x from unnest(array[u.manager_id, ra.member_id]) x where x is not null)::text[]
		from role_assignments ra join members m on m.id = ra.member_id join org_units u on u.id = ra.unit_id
		join roles r on r.id = ra.role_id
		where ra.confirm_by < current_date and `+activeSQL+` for update of ra skip locked`)
	if err != nil {
		return 0, err
	}
	type item struct {
		id, member, unit, memberName, unitName, role string
		notify                                       []string
	}
	var list []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.member, &it.unit, &it.memberName, &it.unitName, &it.role, &it.notify); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, it := range list {
		if _, err := tx.Exec(ctx, `update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
			revoke_reason = 'not_confirmed', confirm_by = null where id = $1`, it.id); err != nil {
			return 0, err
		}
		if err := record(ctx, tx, engine.Actor{}, "assignment.lapse", "role_assignment", it.id,
			map[string]any{"unit_id": it.unit, "member_id": it.member}); err != nil {
			return 0, err
		}
		if _, err := notify.EmitDirect(ctx, tx, notify.KindAccess, it.notify, map[string]any{"event": "assignment_lapsed",
			"member": it.memberName, "member_id": it.member, "role": it.role, "unit": it.unitName}); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}
