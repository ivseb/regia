package programs

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/platform/sqlval"
	"strings"
)

func Configuration(ctx context.Context, tx pgx.Tx, a engine.Actor) (json.RawMessage, error) {
	if !a.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	var data json.RawMessage
	err := tx.QueryRow(ctx, `select json_build_object(
 'programs',array(select json_build_object('id',w.id,'name',w.name,'revision',w.revision,'mode',w.visibility,'unit',coalesce(rd.holder_unit_id::text,''),'owner',w.manager_id,'triage',coalesce(w.triage_id::text,''),
 'descendants',coalesce(rd.holder_include_sub,false),'archived',w.archived,'until',coalesce(w.expires_on::text,''),
 'assignments',array(select json_build_object('member',coalesce(x.member_id::text,''),'team',coalesce(x.holder_unit_id::text,''),'group',coalesce(x.group_id::text,''),
 'duty',substr(r.key,6),'until',coalesce((x.expires_at-interval '1 day')::date::text,'')) from role_assignments x join roles r on r.id=x.role_id and r.key like 'unit\_%'
 where x.unit_id=w.id and x.origin='manual' order by x.created_at,x.id),
 'spaces',array(select a.space_id from program_spaces a join spaces s on s.id=a.space_id and not s.archived where a.program_id=w.id order by s.name),
 'applications',array(select json_build_object('id',application_id,'team',team_id,'planner',coalesce(planner_id::text,'')) from program_applications where program_id=w.id order by application_id))
 from org_units w left join lateral (select ra.holder_unit_id,ra.holder_include_sub from role_assignments ra
 join roles r on r.id=ra.role_id and r.key='unit_read' where ra.unit_id=w.id and ra.origin='system' limit 1) rd on true
 where w.kind='program' order by w.name),
 'members',array(select json_build_object('id',id,'name',display_name) from members where status='active' order by display_name),
 'groups',array(select json_build_object('id',id,'name',name) from groups order by name),
 'spaces',array(select json_build_object('id',s.id,'name',s.name,'kind',case when s.kind='knowledge' then 'knowledge' else 'delivery' end)
 from spaces s where not s.archived and (s.kind='knowledge' or exists(select from org_units t where t.kind='team' and t.space_id=s.id and not t.archived)) order by s.name),
 'teams',array(select json_build_object('id',id,'name',name,'space',space_id,'ready',exists(select from spaces sp where sp.id=space_id and not sp.archived and coalesce(sp.settings->>'access','')<>'restricted')) from org_units where kind='team' and not archived order by name),
 'units',array(select json_build_object('id',id,'name',name) from org_units where kind<>'program' order by name),
 'applications',array(select json_build_object('id',e.id,'name',e.title,'team',x.owner_team_id) from ext_application x
 join elements e on e.id=x.element_id where e.deleted_at is null and e.confidential_root_id is null order by e.title))`).Scan(&data)
	return data, err
}

// focusUnits: le unità che la persona può scegliere come perimetro, nell'ordine dell'albero. Chi amministra
// e chi, interno, legge tutta l'organizzazione le ha tutte; gli altri quelle di cui fa parte, che guida o su
// cui ha un incarico. Scegliere un'unità restringe soltanto gli elenchi, quindi non serve altro controllo.
const focusUnits = `array(with recursive tree(id, name, kind, depth, path) as (
 select id, name, kind, 0, array[name::text] from org_units where parent_id is null and kind <> 'program' and not archived
 union all
 select u.id, u.name, u.kind, t.depth + 1, t.path || u.name::text from org_units u join tree t on u.parent_id = t.id
 where u.kind <> 'program' and not u.archived)
 select json_build_object('id', id, 'name', name, 'kind', kind, 'depth', depth) from tree
 where $2 or ($3 and member_internal($1)) or id in (select unit_id from unit_grants($1))
 or id in (select unit_id from unit_members where member_id = $1 and (valid_to is null or valid_to >= current_date))
 order by path)`

func Overview(ctx context.Context, tx pgx.Tx, a engine.Actor) (json.RawMessage, error) {
	var data json.RawMessage
	err := tx.QueryRow(ctx, `with mine as materialized(select * from program_duties($1)), accessible as (
 select w.* from live_programs() w where $2 or id in(select program_id from mine)
 )
 select json_build_object('admin',$2,'explore',$3 and exists(select from members where id=$1 and member_type='standard'),
 'planning',exists(select from program_applications x join mine m on x.program_id=m.program_id
 where x.planner_id=$1 and m.duty in ('test','business','coordinate')),
 'shared',$3 and exists(select from members where id=$1 and member_type='standard') and exists(
 select from program_publications p join live_programs() w on w.id=p.program_id
 where w.visibility='open' or w.visibility='summary' and p.published),
 'conditions',array(select json_build_object('id',c.id,'name',d.external_id,'cycle',c.cycle_id,'app',e.title,'application',e.id,
 'due',c.due_on,'target',c.target_version,'canClose',(c.verifier_id=$1 or $2) and not d.open,'workaround',c.workaround)
 from acceptance_conditions c join test_sets s on s.id=c.cycle_id and s.acceptance_status='signed'
 join test_defects d on d.id=c.defect_id join elements e on e.id=s.application_element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 where c.closed_at is null and ($2 or c.verifier_id=$1 or c.owner_id=$1 or s.acceptance_signed_by=$1 or (c.due_on<current_date and exists(
 select from acceptance_targets t join program_duties($1) a on a.program_id=t.program_id and a.duty='coordinate'
 join org_units w on w.id=t.program_id where t.cycle_id=c.cycle_id and w.manager_id=$1))) order by c.due_on),
 'tasks',array(select distinct jsonb_build_object('id',i.id,'name',e.title,'cycle',s.name,'version',s.release)
 from test_set_items i join test_sets s on i.test_set_id=s.id and s.origin='native' and s.status='open'
 join acceptance_targets t on t.cycle_id=s.id join mine m on m.program_id=t.program_id and m.duty in ('test','business','coordinate')
 join elements e on e.id=i.test_case_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 where i.assignee_id=$1 and s.acceptance_status not in ('signed','requested') and i.status not in ('passed','na')),
 'programs',array(select json_build_object('name',w.name,'id',w.id,'mode',w.visibility,
 'duties',array(select duty from mine where program_id=w.id),
 'apps',array(select json_build_object('id',e.id,'name',e.title) from program_applications x join elements e on e.id=x.application_id
 where x.program_id=w.id and e.deleted_at is null and e.confidential_root_id is null and ($2 or exists(select from mine where program_id=w.id and duty in ('business','test','coordinate'))) order by e.title)
 ) from accessible w order by w.name),
 'units',`+focusUnits+`)`, sqlval.Nullable(a.MemberID), a.Has("tenant.admin"), a.Has("element.read")).Scan(&data)
	return data, err
}

type Publication struct {
	Ref          string   `json:"ref"`
	Program      string   `json:"program"`
	Participants []string `json:"participants"`
	Headline     string   `json:"headline"`
	Summary      string   `json:"summary"`
	Milestone    string   `json:"milestone"`
	Reason       string   `json:"reason"`
}

func Publish(ctx context.Context, tx pgx.Tx, a engine.Actor, p Publication) error {
	if !a.Has("tenant.admin") {
		return engine.ErrForbidden
	}
	if !engine.IsUUID(p.Program) || !validDate(p.Milestone) || len(p.Summary) > 1000 || len(p.Headline) > 200 {
		return invalid(ctx)
	}
	var id string
	var private bool
	err := tx.QueryRow(ctx, `select e.id::text,e.confidential_root_id is not null or coalesce(s.settings->>'access'='restricted',false)
 from elements e join element_types t on t.id=e.type_id join spaces s on s.id=e.space_id
 where e.ref=$1 and t.key in ('project','business_request') and e.deleted_at is null
 and (e.program_root_id is null or e.program_root_id=e.id) for update of e`, strings.ToUpper(strings.TrimSpace(p.Ref))).Scan(&id, &private)
	if err != nil {
		return engine.ErrNotFound
	}
	published := strings.TrimSpace(p.Headline) != "" && strings.TrimSpace(p.Summary) != ""
	if private && (published || len(p.Participants) > 0) {
		return engine.ErrForbidden
	}
	// Azione rimasta quella già scritta nel registro, che non si riscrive (catena di hash).
	if err = record(ctx, tx, a, "area.share", "element", id, p.Reason); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into program_publications(tenant_id,element_id,program_id,headline,summary,milestone,published)
 values(app_tenant(),$1,$2,$3,$4,$5::text::date,$6)
 on conflict(tenant_id,element_id) do update set program_id=$2,headline=$3,summary=$4,milestone=$5::text::date,published=$6`,
		id, p.Program, p.Headline, p.Summary, sqlval.Nullable(p.Milestone), published)
	if err != nil {
		return invalid(ctx)
	}
	if _, err = tx.Exec(ctx, "delete from program_participants where element_id=$1", id); err != nil {
		return err
	}
	for _, pid := range p.Participants {
		if !engine.IsUUID(pid) || pid == p.Program {
			return invalid(ctx)
		}
		if _, err = tx.Exec(ctx, "insert into program_participants values(app_tenant(),$1,$2)", id, pid); err != nil {
			return invalid(ctx)
		}
	}
	_, err = tx.Exec(ctx, `with recursive tree(id) as (select $1::uuid union
 select e.id from elements e join tree t on e.parent_id=t.id where e.program_root_id is null or e.program_root_id=$1)
 update elements set program_root_id=$1 where id in(select id from tree) and program_root_id is null`, id)
	return err
}

func Items(ctx context.Context, tx pgx.Tx, a engine.Actor, program string, mine bool) (json.RawMessage, error) {
	if !a.Has("element.read") {
		return nil, engine.ErrForbidden
	}
	if program != "" && program != "all" && !engine.IsUUID(program) {
		return nil, invalid(ctx)
	}
	var data json.RawMessage
	err := tx.QueryRow(ctx, itemsSQL, a.MemberID, program, mine, a.Has("tenant.admin")).Scan(&data)
	return data, err
}

// La sintesi non contiene chiave, titolo originale, stato tecnico o collegamenti.
// Il dettaglio deriva da elements, con i controlli del programma e della riservatezza.
const itemsSQL = `with mine as materialized(select program_id from program_duties($1)),
 visible as (select p.*,w.name,w.manager_id as owner_id,w.visibility as mode from program_publications p join live_programs() w on w.id=p.program_id
 where ($2='all' or exists(select from (select p.program_id as program union select x.program_id from program_participants x where x.element_id=p.element_id) ids
 where ($2='' or ids.program::text=$2) and ($4 or ids.program in(select program_id from mine)))))
 select coalesce(json_agg(result),'[]') from (
 select p.name as program, m.display_name as owner,p.milestone,e.ref,
 case when e.id is null then p.headline else e.title end as title,p.summary
 from visible p join members m on m.id=p.owner_id
 left join elements e on e.id=p.element_id and e.deleted_at is null
 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 and not exists(select from spaces s where s.id=e.space_id and s.settings->>'access'='restricted' and not $4)
 where (e.id is not null or (p.published and p.mode='summary' and exists(select from members where id=$1 and member_type='standard')))
 and (not $3 or e.assignee_id=$1 or e.reporter_id=$1 or exists(select from role_assignments sh
 where sh.element_id=e.id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $1)))
 order by p.milestone nulls last,title limit 300) result`
