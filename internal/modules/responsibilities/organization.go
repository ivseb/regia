// Package responsibilities legge e scrive ciò che serve alla pagina «Responsabilità»: le regole di governo
// dell'organizzazione, la lista dei riesami in sospeso dell'amministratore e la fotografia di gruppi, organi,
// firmatari nominativi e incarichi coperti da meno di due persone.
package responsibilities

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/rbac"
)

// Organization dà in JSON la fotografia delle responsabilità dell'organizzazione vista dal membro (per segnare
// i riesami che ha aperto lui).
func Organization(ctx context.Context, tx pgx.Tx, memberID string) (json.RawMessage, error) {
	var data json.RawMessage
	err := tx.QueryRow(ctx, organizationSQL, memberID).Scan(&data)
	return data, err
}

// SaveRules scrive le regole se la revisione coincide con quella in vigore (0 per la prima volta); dice quante
// righe sono cambiate (0 se le regole sono già cambiate).
func SaveRules(ctx context.Context, tx pgx.Tx, rules rbac.Rules, revision int) (int64, error) {
	tag, err := tx.Exec(ctx, `insert into responsibility_rules(tenant_id,rules) select app_tenant(),$1 where $2::int=0 or exists(select 1 from responsibility_rules where revision=$2)
 on conflict(tenant_id) do update set rules=excluded.rules,revision=responsibility_rules.revision+1
 where responsibility_rules.revision=$2`, rules, revision)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ReviewDone segna come riesaminata una voce ancora aperta, purché la riesamini una persona diversa da chi
// l'ha aperta; dice quante righe sono cambiate.
func ReviewDone(ctx context.Context, tx pgx.Tx, memberID, note, id string) (int64, error) {
	tag, err := tx.Exec(ctx, `update admin_reviews set reviewed_at=now(),reviewed_by=$1,note=$2 where id::text=$3 and actor<>$1 and reviewed_at is null`, memberID, note, id)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ApplyOperatingModelRoles aggiunge gli incarichi del modello operativo, privi di permessi, senza alterare
// nomine o denominazioni personalizzate.
func ApplyOperatingModelRoles(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `insert into roles(tenant_id,key,name,scopes) values
 (app_tenant(),'ops_hub','OPS HUB · coordinamento di programma','{object}'),
 (app_tenant(),'ops_program','Referente OPS · programma','{object}'),
 (app_tenant(),'ops_stream','PM OPS · stream','{object}'),
 (app_tenant(),'data_owner','Titolare del dato · misurazione','{object}')
 on conflict do nothing`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `update roles set name=case key when 'grc_reviewer' then 'Compliance · controlli' when 'compliance' then 'Compliance · domanda' else 'Referente rischi · incarico' end
 where (key in ('grc_reviewer','compliance') and name='Compliance') or (key='risk_committee' and name='Comitato rischi')`)
	return err
}

// I votanti sono deduplicati da body_effective_members. Il margine è una
// simulazione di assenza e non una dichiarazione di presenza in seduta.
const organizationSQL = `with voters as materialized (
select b.id,b.name,b.quorum,array(select distinct m.id from body_effective_members(b.id) bm
 join members m on m.id=bm.member_id and m.status='active' where bm.voting) ids
 from governance_bodies b where not b.archived
), teams as materialized (
select g.id,g.name,array(select distinct m.id from group_effective_members(g.id) gm(member_id)
 join members m on m.id=gm.member_id and m.status='active') ids
 from groups g
), assigned as (
select distinct a.id,a.name,ap->>'member' member
 from approval_policies a cross join lateral jsonb_array_elements(nullif(a.rules->'rules','null'::jsonb)) r
 cross join lateral jsonb_array_elements(nullif(r->'steps','null'::jsonb)) st
 cross join lateral jsonb_array_elements(nullif(st->'approvers','null'::jsonb)) ap
 where a.active and ap ? 'member'
), offices as (
select co.area,co.kind,co.key,array(select distinct m.id from members m where m.status='active' and (m.id=co.member_id or m.id in(select unnest(t.ids) from teams t where t.id=co.group_id)
 or m.id in(select um.member_id from unit_members um where um.unit_id=co.holder_unit_id and (um.valid_to is null or um.valid_to>=current_date)))) ids
 from config_assignments co
)
select jsonb_build_object(
 'rules',coalesce((select rules from responsibility_rules),'{}'),
 'revision',coalesce((select revision from responsibility_rules),0),
 'tom',(select count(*)=4 from roles where key in ('ops_hub','ops_program','ops_stream','data_owner')),
 'reviews',coalesce((select jsonb_agg(x) from (select r.id,r.action,coalesce(m.display_name,'—') as actor,r.actor=$1 as mine,r.reason, r.created_at as at,e.ref as ref
 from admin_reviews r left join members m on m.id=r.actor left join elements e on e.id=r.element_id
 where r.reviewed_at is null order by (r.actor=$1),r.created_at limit 100)x),'[]'),
 'pending',(select count(*) from admin_reviews where reviewed_at is null),
 'groups',coalesce((select jsonb_agg(x) from (select t.id,t.name,cardinality(t.ids) as size,(select count(*) from role_assignments s where s.group_id=t.id) as uses from teams t order by cardinality(t.ids),t.name)x),'[]'),
 'bodies',coalesce((select jsonb_agg(x) from (select b.name,cardinality(b.ids) as size,coalesce(b.quorum,cardinality(b.ids)/2+1) as quorum,
 array(select o.name from voters o where o.id<>b.id and o.ids && b.ids order by o.name) as shared
 from voters b order by b.name)x),'[]'),
 'named',coalesce((select jsonb_agg(x) from (select a.name,coalesce(m.display_name,'—') person,coalesce(m.status='active',false) active,
 array(select distinct n.display_name from delegations d join members n on n.id=d.to_member_id and n.status='active'
 where d.from_member_id=m.id and d.to_member_id<>m.id and d.scope in ('approvals','all') and now() between d.valid_from and d.valid_to
 and not exists(select 1 from assigned aa where aa.id=a.id and aa.member=n.id::text)) as backups
 from assigned a left join members m on m.id::text=a.member order by a.name,person)x),'[]'),
 'offices',coalesce((select jsonb_agg(x) from (select o.area,o.kind,o.key,cardinality(o.ids) as size from offices o where cardinality(o.ids)<2 order by 4,1,2,3)x),'[]')
)`
