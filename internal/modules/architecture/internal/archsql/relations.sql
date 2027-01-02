-- Le tre letture delle relazioni ripetono lo stesso elenco di colonne e di join: sqlc non compone frammenti.

-- name: ListRelations :many
select r.id, rt.key as type_key, rt.outward_name as type_name, coalesce(rt.ea_category, '')::text as category,
       se.id as source_id, coalesce(se.ref, '')::text as source_key, se.title as source_name, st.key as source_type, coalesce(sa.code, sc.code) as source_code,
       te.id as target_id, coalesce(te.ref, '')::text as target_key, te.title as target_name, tt.key as target_type, coalesce(ta.code, tc.code) as target_code,
       case when true then (select p.ref from elements p join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
         where p.tenant_id = se.tenant_id and p.id = se.parent_id and p.deleted_at is null
           and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))) end as source_parent,
       case when true then (select p.ref from elements p join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
         where p.tenant_id = te.tenant_id and p.id = te.parent_id and p.deleted_at is null
           and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))) end as target_parent,
       r.attrs, r.created_at
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
join elements se on se.tenant_id = r.tenant_id and se.id = r.source_id and se.deleted_at is null and (se.confidential_root_id is null or conf_viewer_ok(se.confidential_root_id))
join element_types st on st.tenant_id = se.tenant_id and st.id = se.type_id
join spaces ss on ss.tenant_id = se.tenant_id and ss.id = se.space_id
left join ext_application sa on sa.tenant_id = se.tenant_id and sa.element_id = se.id
left join ext_capability sc on sc.tenant_id = se.tenant_id and sc.element_id = se.id
join elements te on te.tenant_id = r.tenant_id and te.id = r.target_id and te.deleted_at is null and (te.confidential_root_id is null or conf_viewer_ok(te.confidential_root_id))
join element_types tt on tt.tenant_id = te.tenant_id and tt.id = te.type_id
join spaces ts on ts.tenant_id = te.tenant_id and ts.id = te.space_id
left join ext_application ta on ta.tenant_id = te.tenant_id and ta.element_id = te.id
left join ext_capability tc on tc.tenant_id = te.tenant_id and tc.element_id = te.id
where rt.ea_category is not null and (sqlc.arg(category)::text = '' or rt.ea_category = sqlc.arg(category)::text)
  and (sqlc.arg(element_id)::text = '' or r.source_id::text = sqlc.arg(element_id)::text or r.target_id::text = sqlc.arg(element_id)::text)
  and (sqlc.arg(filter)::text = '' or strpos(lower(concat_ws(' ',se.title,se.ref,sa.code,sc.code,rt.outward_name,te.title,te.ref,ta.code,tc.code,r.attrs::text)),lower(sqlc.arg(filter)::text))>0)
  and (sqlc.arg(scope)::text = '' or (sqlc.arg(scope)::text = 'architecture') =
       (st.key in ('application', 'logical_asset', 'capability') and tt.key in ('application', 'logical_asset', 'capability')))
order by se.title,rt.outward_name,te.title,r.id limit sqlc.arg(row_limit) offset sqlc.arg(row_offset);

-- name: RelationByID :many
select r.id, rt.key as type_key, rt.outward_name as type_name, coalesce(rt.ea_category, '')::text as category,
       se.id as source_id, coalesce(se.ref, '')::text as source_key, se.title as source_name, st.key as source_type, coalesce(sa.code, sc.code) as source_code,
       te.id as target_id, coalesce(te.ref, '')::text as target_key, te.title as target_name, tt.key as target_type, coalesce(ta.code, tc.code) as target_code,
       case when true then (select p.ref from elements p join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
         where p.tenant_id = se.tenant_id and p.id = se.parent_id and p.deleted_at is null
           and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))) end as source_parent,
       case when true then (select p.ref from elements p join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
         where p.tenant_id = te.tenant_id and p.id = te.parent_id and p.deleted_at is null
           and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))) end as target_parent,
       r.attrs, r.created_at
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
join elements se on se.tenant_id = r.tenant_id and se.id = r.source_id and se.deleted_at is null and (se.confidential_root_id is null or conf_viewer_ok(se.confidential_root_id))
join element_types st on st.tenant_id = se.tenant_id and st.id = se.type_id
join spaces ss on ss.tenant_id = se.tenant_id and ss.id = se.space_id
left join ext_application sa on sa.tenant_id = se.tenant_id and sa.element_id = se.id
left join ext_capability sc on sc.tenant_id = se.tenant_id and sc.element_id = se.id
join elements te on te.tenant_id = r.tenant_id and te.id = r.target_id and te.deleted_at is null and (te.confidential_root_id is null or conf_viewer_ok(te.confidential_root_id))
join element_types tt on tt.tenant_id = te.tenant_id and tt.id = te.type_id
join spaces ts on ts.tenant_id = te.tenant_id and ts.id = te.space_id
left join ext_application ta on ta.tenant_id = te.tenant_id and ta.element_id = te.id
left join ext_capability tc on tc.tenant_id = te.tenant_id and tc.element_id = te.id
where r.id = $1 and rt.ea_category is not null;

-- name: ExportDependencies :many
select r.id, rt.key as type_key, rt.outward_name as type_name, coalesce(rt.ea_category, '')::text as category,
       se.id as source_id, coalesce(se.ref, '')::text as source_key, se.title as source_name, st.key as source_type, coalesce(sa.code, sc.code) as source_code,
       te.id as target_id, coalesce(te.ref, '')::text as target_key, te.title as target_name, tt.key as target_type, coalesce(ta.code, tc.code) as target_code,
       case when true then (select p.ref from elements p join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
         where p.tenant_id = se.tenant_id and p.id = se.parent_id and p.deleted_at is null
           and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))) end as source_parent,
       case when true then (select p.ref from elements p join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
         where p.tenant_id = te.tenant_id and p.id = te.parent_id and p.deleted_at is null
           and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))) end as target_parent,
       r.attrs, r.created_at
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
join elements se on se.tenant_id = r.tenant_id and se.id = r.source_id and se.deleted_at is null and (se.confidential_root_id is null or conf_viewer_ok(se.confidential_root_id))
join element_types st on st.tenant_id = se.tenant_id and st.id = se.type_id
join spaces ss on ss.tenant_id = se.tenant_id and ss.id = se.space_id
left join ext_application sa on sa.tenant_id = se.tenant_id and sa.element_id = se.id
left join ext_capability sc on sc.tenant_id = se.tenant_id and sc.element_id = se.id
join elements te on te.tenant_id = r.tenant_id and te.id = r.target_id and te.deleted_at is null and (te.confidential_root_id is null or conf_viewer_ok(te.confidential_root_id))
join element_types tt on tt.tenant_id = te.tenant_id and tt.id = te.type_id
join spaces ts on ts.tenant_id = te.tenant_id and ts.id = te.space_id
left join ext_application ta on ta.tenant_id = te.tenant_id and ta.element_id = te.id
left join ext_capability tc on tc.tenant_id = te.tenant_id and tc.element_id = te.id
where rt.ea_category = sqlc.arg(category)::text
  and (rt.key <> 'depends_on' or (st.key = any(sqlc.arg(node_types)::text[]) and tt.key = any(sqlc.arg(node_types)::text[])))
order by se.title, rt.outward_name, te.title limit 5000;

-- name: InsertRelation :execrows
insert into relations (tenant_id, id, type_id, source_id, target_id, attrs, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(type_id), sqlc.arg(source_id), sqlc.arg(target_id), sqlc.arg(attrs), sqlc.narg(member_id)::uuid) on conflict do nothing;

-- name: SetRelationAttrs :exec
update relations set attrs = $2 where id = $1;

-- name: DeleteRelation :exec
delete from relations where id = $1;
