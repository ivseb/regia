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

// MoveConfigOwners passa a chi subentra le deleghe della configurazione; se ha già la stessa delega, quella
// vecchia si toglie e basta. Dice quante deleghe sono state tolte o passate.
func MoveConfigOwners(ctx context.Context, tx pgx.Tx, from, to string) (int, error) {
	moved := 0
	tag, err := tx.Exec(ctx, `delete from config_owners o where o.member_id = $1 and exists (select 1 from config_owners x
		where x.tenant_id = o.tenant_id and x.member_id = $2 and x.area = o.area and x.kind = o.kind and x.key = o.key)`, from, to)
	if err != nil {
		return 0, err
	}
	moved += int(tag.RowsAffected())
	tag, err = tx.Exec(ctx, `update config_owners set member_id = $2 where member_id = $1`, from, to)
	if err != nil {
		return 0, err
	}
	return moved + int(tag.RowsAffected()), nil
}
