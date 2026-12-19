package admin

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ObjectAccessMember è una persona della pagina «chi accede a questo oggetto».
type ObjectAccessMember struct {
	ID, Name, MemberType, Account string
	Active                        bool
}

// ObjectAccessMembers elenca una pagina di persone, tutte o quella indicata, filtrate per nome o email;
// Active dice se hanno un accesso valido oggi.
func ObjectAccessMembers(ctx context.Context, tx pgx.Tx, member, filter string, offset, limit int) ([]ObjectAccessMember, error) {
	rows, err := tx.Query(ctx, `select id, display_name, member_type, coalesce(account_id::text,''),
			status='active' and account_id is not null and (access_until is null or access_until > now())
			from members where ($1 = '' or id = nullif($1,'')::uuid)
			  and ($2 = '' or strpos(lower(display_name),lower($2)) > 0 or strpos(lower(email),lower($2)) > 0)
			order by lower(display_name),id offset $3 limit $4`, member, filter, offset, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ObjectAccessMember, error) {
		var m ObjectAccessMember
		err := row.Scan(&m.ID, &m.Name, &m.MemberType, &m.Account, &m.Active)
		return m, err
	})
}

// ActAsMember fa valere nella transazione le regole di visibilità del membro indicato.
func ActAsMember(ctx context.Context, tx pgx.Tx, memberID string) error {
	_, err := tx.Exec(ctx, `select set_config('app.viewer',$1,true),set_config('app.member_id',$1,true)`, memberID)
	return err
}

// ObjectAccessSources elenca le fonti (ruolo, gruppo) da cui il membro ha accesso all'oggetto: solo quelle
// pertinenti all'oggetto, al suo spazio e ai permessi di lettura e modifica.
func ObjectAccessSources(ctx context.Context, tx pgx.Tx, memberID, spaceID, elementID, readPermission string, restricted bool) ([]string, error) {
	rows, err := tx.Query(ctx, `
		with mg as (select member_groups($1) as id), sources as (
		  select r.name as role, g.name as grp
		    from role_assignments ra join roles r on r.id = ra.role_id
		    left join groups g on g.id = ra.group_id
		    where (ra.space_id=$2 or ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and not $5)
		    and (ra.member_id=$1 or ra.group_id in (select id from mg))
		    and r.permissions && array['*','element.read','element.write',$4]
		  union
		  select sr.name,g.name from role_assignments sh join roles sr on sr.id = sh.role_id
		    left join groups g on g.id=sh.group_id
		    where sh.element_id=$3 and (sh.member_id=$1 or sh.group_id in (select id from mg))
		  union
		  select g.name,null from element_visibility v join groups g on g.id=v.group_id
		    join elements e on e.confidential_root_id=v.element_id
		    where e.id=$3 and v.group_id in (select id from mg)
		)
		select distinct concat_ws(' → ',grp,role) from sources order by 1`, memberID, spaceID, elementID, readPermission, restricted)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
