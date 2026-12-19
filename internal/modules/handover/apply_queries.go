package handover

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// updates sono le riassegnazioni dirette: $1 è chi lascia, $2 chi subentra.
var updates = map[string]string{
	KindControl:    `update ext_control set owner_id = $2 where owner_id = $1`,
	KindTeam:       `update org_units set manager_id = $2 where kind = 'team' and manager_id = $1 and not archived`,
	KindSpace:      `update spaces set lead_id = $2 where lead_id = $1 and not archived`,
	KindUnit:       `update org_units set manager_id = $2 where kind <> 'team' and manager_id = $1 and not archived`,
	KindReviewTeam: `update review_teams set lead_id = $2 where lead_id = $1 and not archived`,
}

// Reassign passa a chi subentra ciò che si riassegna con un solo aggiornamento (controlli senza il modulo,
// team, spazi, unità, team valutatori) e dice quante righe sono passate.
func Reassign(ctx context.Context, tx pgx.Tx, kind, from, to string) (int, error) {
	tag, err := tx.Exec(ctx, updates[kind], from, to)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// ActiveMemberName dà il nome di una persona attiva a cui si possono passare le consegne (non richiedenti,
// servizi o auditor); pgx.ErrNoRows se non esiste o non è idonea.
func ActiveMemberName(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select display_name from members where id = $1 and status = 'active'
		and member_type not in ('requester', 'service')`, id).Scan(&name)
	return name, err
}

// MoveBodies passa agli organi (non archiviati) il presidente e il segretario, e il seggio con lo stesso
// diritto di voto (se chi subentra già siede nell'organo il voto resta quello più ampio). Il presidente è sempre
// membro votante dell'organo.
func MoveBodies(ctx context.Context, tx pgx.Tx, from, to string) error {
	if _, err := tx.Exec(ctx, `update governance_bodies set chair_id = $2 where chair_id = $1 and not archived`, from, to); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update governance_bodies set secretary_id = $2 where secretary_id = $1 and not archived`, from, to); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id, voting)
		select m.tenant_id, m.body_id, $2::uuid, m.voting from governance_body_members m
		join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived
		where m.member_id = $1
		on conflict (tenant_id, body_id, member_id) do update set voting = governance_body_members.voting or excluded.voting`, from, to); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id, voting)
		select b.tenant_id, b.id, $1::uuid, true from governance_bodies b where b.chair_id = $1 and not b.archived
		on conflict (tenant_id, body_id, member_id) do update set voting = true`, to); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `delete from governance_body_members m using governance_bodies b
		where b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived and m.member_id = $1`, from)
	return err
}

// MoveConfigOwners passa a chi subentra gli incarichi di gestore della configurazione (stesso ruolo, area o oggetto
// e scadenza) e revoca quelli di chi lascia; se chi subentra ha già lo stesso incarico non si raddoppia. Dice quanti
// ne ha chiusi.
func MoveConfigOwners(ctx context.Context, tx pgx.Tx, from, to, by, reason string) (int, error) {
	if _, err := tx.Exec(ctx, `insert into role_assignments (tenant_id, role_id, member_id, config_kind, config_key, expires_at, origin, reason, granted_by)
		select c.tenant_id, c.role_id, $2, c.config_kind, c.config_key, c.expires_at, 'manual', $4, nullif($3, '')::uuid
		from role_assignments c join roles r on r.tenant_id = c.tenant_id and r.id = c.role_id and r.config_area is not null
		where c.member_id = $1 and c.revoked_at is null and assignment_active(c.valid_from, c.expires_at)
		  and not exists (select from role_assignments x where x.member_id = $2 and x.role_id = c.role_id
		    and x.config_kind is not distinct from c.config_kind and x.config_key is not distinct from c.config_key
		    and x.revoked_at is null and assignment_active(x.valid_from, x.expires_at))`, from, to, by, reason); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `update role_assignments c set expires_at = greatest(now(), c.valid_from), revoked_at = now(),
		revoked_by = nullif($2, '')::uuid, revoke_reason = $3
		from roles r where r.tenant_id = c.tenant_id and r.id = c.role_id and r.config_area is not null
		  and c.member_id = $1 and c.revoked_at is null and assignment_active(c.valid_from, c.expires_at)`, from, by, reason)
	return int(tag.RowsAffected()), err
}

// MoveAssignments passa a chi subentra gli incarichi su un'unità (stesso ruolo, unità, sotto-unità e scadenza;
// se ne ha già uno uguale non si raddoppia) e revoca quelli di chi lascia, con il motivo. Dice quanti ne sono passati.
func MoveAssignments(ctx context.Context, tx pgx.Tx, from, to, by, reason string) (int, error) {
	if _, err := tx.Exec(ctx, `insert into role_assignments (tenant_id, role_id, member_id, unit_id, include_sub, expires_at, origin, reason, granted_by)
		select ra.tenant_id, ra.role_id, $2, ra.unit_id, ra.include_sub, ra.expires_at, 'manual', $4, nullif($3, '')::uuid
		from role_assignments ra
		where ra.member_id = $1 and ra.unit_id is not null and ra.revoked_at is null and ra.origin <> 'idp'
		  and assignment_active(ra.valid_from, ra.expires_at)
		  and not exists (select from role_assignments x where x.member_id = $2 and x.unit_id = ra.unit_id and x.role_id = ra.role_id
		    and x.revoked_at is null and assignment_active(x.valid_from, x.expires_at))`, from, to, by, reason); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
		revoked_by = nullif($2, '')::uuid, revoke_reason = $3
		where member_id = $1 and unit_id is not null and revoked_at is null and origin <> 'idp' and assignment_active(valid_from, expires_at)`, from, by, reason)
	return int(tag.RowsAffected()), err
}
