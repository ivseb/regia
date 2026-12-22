-- name: ListMandates :many
with scope as (
 select distinct w.id program,w.name,app.id application,app.title,pr.id project,
 coalesce(nullif(p.headline,''),pr.title) project_name,sp.key space,sp.id space_id,w.manager_id as owner_id,o.display_name
 from program_applications x join org_units w on w.id=x.program_id
 join members o on o.id=w.manager_id and o.status='active' and (o.access_until is null or o.access_until>now())
 join members actor on actor.id=x.planner_id and actor.member_type<>'supplier'
 join org_units t on t.id=x.team_id and not t.archived
 join spaces sp on sp.id=t.space_id and not sp.archived and coalesce(sp.settings->>'access','')<>'restricted'
 join elements app on app.id=x.application_id and app.deleted_at is null and app.confidential_root_id is null
 join program_publications p on p.program_id=w.id or exists(select from program_participants ap where ap.element_id=p.element_id and ap.program_id=w.id)
 join elements pr on pr.id=p.element_id and pr.deleted_at is null and pr.confidential_root_id is null
 join element_types et on et.id=pr.type_id and et.key='project'
 join spaces ps on ps.id=pr.space_id and not ps.archived and coalesce(ps.settings->>'access','')<>'restricted'
 where x.planner_id=sqlc.arg(member_id)::uuid and o.id<>sqlc.arg(member_id)::uuid and exists(select from program_duties(sqlc.arg(member_id)::uuid) a
 where a.program_id=w.id and a.duty in ('business','test','coordinate'))
 and (actor.member_type='standard' or p.published)
)
select s.program::text as program,s.name,s.application::text as application,s.title,s.project::text as project,s.project_name,s.space,s.owner_id::text as owner_id,s.display_name,
 coalesce((select jsonb_agg(z order by z->>'name') from (select jsonb_build_object('id',m.id,'name',m.display_name) z from members m
 where m.member_type<>'supplier' and exists(select from program_duties(m.id) d where d.program_id=s.program and d.duty in ('business','test','coordinate'))
  ) names),'[]'::jsonb)::jsonb as testers,
 coalesce((select jsonb_agg(jsonb_build_object('id',c.id,'name',c.name,'version',c.release,'status',c.acceptance_status,
 'ready',c.status='open' and c.acceptance_status in ('none','rejected') and exists(select from test_set_items i where i.test_set_id=c.id)
 and not exists(select from test_set_items i where i.test_set_id=c.id and i.status not in ('passed','na'))) order by c.updated_at desc)
 from test_sets c join acceptance_plans p on p.anchor_id=c.id and p.delegated
 join acceptance_targets t on t.anchor_id=c.id and t.program_id=s.program and t.signer_id=s.owner_id
 where c.application_element_id=s.application and c.project_element_id=s.project and c.created_by=sqlc.arg(member_id)::uuid
 and not exists(select from test_set_items it join elements tc on tc.id=it.test_case_id
 where it.test_set_id=c.id and (tc.space_id<>s.space_id or tc.created_by is distinct from sqlc.arg(member_id)::uuid or tc.deleted_at is not null or tc.confidential_root_id is not null))
 ), '[]'::jsonb)::jsonb as cycles
 from scope s order by s.name,s.title,s.project_name;

-- name: MarkPlanDelegated :exec
update acceptance_plans set delegated=true where anchor_id=$1;
