-- Il lavoro che un fornitore può vedere: story e difetti collegati («collegato a») a un'applicazione del suo perimetro.

-- name: PortalWorkItems :many
-- Le story e i difetti delle applicazioni affidate, i più recenti per primi.
select e.id::text as id, coalesce(e.ref, '')::text as key, t.key as type, t.name as type_name, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
  m.display_name as assignee, coalesce(ap.ref, '')::text as application_key, ap.title as application_title, e.updated_at
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'relates'
join elements e on e.tenant_id = r.tenant_id and e.deleted_at is null
     and (e.id = r.source_id or e.id = r.target_id) and conf_can_see(e.confidential_root_id, sqlc.arg(member_id)::uuid)
join elements ap on ap.tenant_id = r.tenant_id and ap.deleted_at is null
     and ap.id = case when e.id = r.source_id then r.target_id else r.source_id end
     and ap.id in (select perimeter_apps(sqlc.arg(member_id)::uuid))
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = any(sqlc.arg(types)::text[])
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members m on m.tenant_id = e.tenant_id and m.id = e.assignee_id
order by e.updated_at desc, e.id limit 500;

-- name: PortalWorkRef :one
-- Risolve la chiave o l'id di una story o un difetto del perimetro; fuori dal perimetro non dà righe.
select e.id::text as id, coalesce(ap.ref, '')::text as application_key, ap.title as application_title
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'relates'
join elements e on e.tenant_id = r.tenant_id and e.deleted_at is null
     and (e.id = r.source_id or e.id = r.target_id) and conf_can_see(e.confidential_root_id, sqlc.arg(member_id)::uuid)
join elements ap on ap.tenant_id = r.tenant_id and ap.deleted_at is null
     and ap.id = case when e.id = r.source_id then r.target_id else r.source_id end
     and ap.id in (select perimeter_apps(sqlc.arg(member_id)::uuid))
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = any(sqlc.arg(types)::text[])
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members m on m.tenant_id = e.tenant_id and m.id = e.assignee_id
where e.ref = sqlc.arg(ref)::text or e.id::text = sqlc.arg(ref)::text limit 1;

-- name: PortalCreateSpace :one
-- Lo spazio dove nasce un nuovo difetto: quello del team proprietario, altrimenti dove vive più lavoro collegato all'applicazione.
select ap.id::text as id, coalesce(
    (select s.key from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
       join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id
      where a.tenant_id = ap.tenant_id and a.element_id = ap.id),
    (select s.key from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'relates'
       join elements e on e.tenant_id = r.tenant_id and e.deleted_at is null and e.id = case when r.source_id = ap.id then r.target_id else r.source_id end
       join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id and et.key = any(sqlc.arg(types)::text[])
       join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
      where (r.source_id = ap.id or r.target_id = ap.id)
      group by s.key order by count(*) desc, s.key limit 1), '')::text as space_key
from elements ap
where ap.deleted_at is null and ap.id in (select perimeter_apps(sqlc.arg(member_id)::uuid)) and (ap.ref = sqlc.arg(app_ref)::text or ap.id::text = sqlc.arg(app_ref)::text);

-- name: LinkToApplication :exec
insert into relations (tenant_id, type_id, source_id, target_id, created_by)
select app_tenant(), rt.id, sqlc.arg(element_id)::uuid, sqlc.arg(application_id)::uuid, sqlc.arg(created_by)::uuid from relation_types rt where rt.key = 'relates';

-- name: PortalMemberName :one
select display_name from members where id = sqlc.arg(member_id)::uuid;
