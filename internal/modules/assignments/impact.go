package assignments

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/sqlval"
)

// Impact dice, prima di salvare, cosa cambia con l'incarico: quanti oggetti stanno nell'ambito, quanti di questi
// la persona potrà leggere o modificare e oggi no, e quante persone riguarda un incarico dato a un gruppo o a
// un'unità. I conteggi seguono la visibilità di chi assegna: non rivelano oggetti che non vede.
type Impact struct {
	Elements int `json:"elements"`
	NewRead  int `json:"new_read"`
	NewWrite int `json:"new_write"`
	People   int `json:"people"`
}

const impactScopeSQL = `with scope as (
	select $1::uuid as id where $2
	union select s from org_subtree($1::uuid) s where not $2
), role as (
	select coalesce(permissions && array['*', 'element.read', 'element.write'], false) as reads,
	       coalesce(permissions && array['*', 'element.write'], false) as writes
	from roles where id = $3::uuid
)
select count(*),
       count(*) filter (where $4::uuid is not null and (select reads from role)
         and not (e.unit_id = any(perimeter_units($4::uuid, 'element.read')))),
       count(*) filter (where $4::uuid is not null and (select writes from role)
         and not (e.unit_id = any(perimeter_units($4::uuid, 'element.write'))))
from elements e where e.deleted_at is null and e.unit_id in (select id from scope)`

const impactPeopleSQL = `select case
	when $1::uuid is not null then 1
	when $2::uuid is not null then (select count(*) from members m where m.status = 'active' and $2::uuid in (select member_groups(m.id)))
	else (select count(distinct um.member_id) from unit_members um
	      where (um.unit_id = $3::uuid or ($4 and um.unit_id in (select org_subtree($3::uuid))))
	        and (um.valid_to is null or um.valid_to > now()))
end`

func impactOf(ctx context.Context, tx pgx.Tx, unitID string, in Input) (Impact, error) {
	var out Impact
	member := sqlval.Nullable(in.MemberID)
	if err := tx.QueryRow(ctx, impactScopeSQL, unitID, in.OnlyThisUnit, in.RoleID, member).
		Scan(&out.Elements, &out.NewRead, &out.NewWrite); err != nil {
		return out, err
	}
	err := tx.QueryRow(ctx, impactPeopleSQL, member, sqlval.Nullable(in.GroupID), sqlval.Nullable(in.HolderUnitID), in.HolderIncludeSub).Scan(&out.People)
	return out, err
}
