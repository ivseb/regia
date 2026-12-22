-- name: ListRollbackCandidates :many
select o.target_id::text as target_id,
  case when o.last_run_id <> o.run_id then 'updated'
       when e.version <> coalesce(o.written_version, 1) then 'modified'
       when exists (select 1 from comments c where c.element_id = e.id and not exists
              (select 1 from import_origins x where x.kind = 'comment' and x.target_id = c.id))
         or exists (select 1 from work_logs w where w.element_id = e.id and not exists
              (select 1 from import_origins x where x.kind = 'work_log' and x.target_id = w.id))
         or exists (select 1 from attachments a where a.element_id = e.id and not exists
              (select 1 from import_created x where x.kind = 'attachment' and x.target_id = a.id)) then 'modified'
       else '' end::text as why
from import_origins o join elements e on e.tenant_id = o.tenant_id and e.id = o.target_id
where o.run_id = sqlc.arg(run_id)::uuid and o.kind = 'element';

-- name: CountRewrittenElements :one
select count(*) from import_origins where last_run_id = sqlc.arg(run_id)::uuid and run_id <> sqlc.arg(run_id)::uuid and kind = 'element';

-- name: DeleteElementWorkLogs :exec
delete from work_logs where element_id = any(sqlc.arg(ids)::uuid[]);

-- name: DeleteElementActivities :exec
delete from activities where element_id = any(sqlc.arg(ids)::uuid[]);

-- name: DeleteImportedElements :execrows
delete from elements where id = any(sqlc.arg(ids)::uuid[]);

-- name: DeleteImportedComments :execrows
delete from comments c using import_origins o
where o.run_id = sqlc.arg(run_id)::uuid and o.kind = 'comment' and c.id = o.target_id and c.edited_at is null
  and not exists (select 1 from import_origins eo where eo.kind = 'element' and eo.target_id = c.element_id and eo.last_run_id <> sqlc.arg(run_id)::uuid);

-- name: DeleteImportedWorkLogs :execrows
delete from work_logs w using import_origins o
where o.run_id = sqlc.arg(run_id)::uuid and o.kind = 'work_log' and w.id = o.target_id
  and not exists (select 1 from import_origins eo where eo.kind = 'element' and eo.target_id = w.element_id and eo.last_run_id <> sqlc.arg(run_id)::uuid);

-- name: DeleteImportedRelations :execrows
delete from relations r using import_created c
where c.run_id = sqlc.arg(run_id)::uuid and c.kind = 'relation' and r.id = c.target_id
  and not exists (select 1 from import_origins eo where eo.kind = 'element' and eo.target_id = r.source_id and eo.last_run_id <> sqlc.arg(run_id)::uuid)
  and not exists (select 1 from import_origins eo where eo.kind = 'element' and eo.target_id = r.target_id and eo.last_run_id <> sqlc.arg(run_id)::uuid);

-- name: RemoveImportedAttachments :exec
update attachments a set removed_at = now() from import_created c
where c.run_id = sqlc.arg(run_id)::uuid and c.kind = 'attachment' and a.id = c.target_id and a.removed_at is null;

-- name: DeleteOrphanOrigins :exec
delete from import_origins o where o.run_id = sqlc.arg(run_id)::uuid and (
  (o.kind = 'element' and not exists (select 1 from elements e where e.id = o.target_id))
  or (o.kind = 'comment' and not exists (select 1 from comments c where c.id = o.target_id))
  or (o.kind = 'work_log' and not exists (select 1 from work_logs w where w.id = o.target_id)));

-- name: ListCreatedConfiguration :many
select kind, target_id::text as target_id from import_created
where run_id = sqlc.arg(run_id)::uuid and kind in ('option', 'field', 'relation_type', 'member', 'space', 'team')
order by case kind when 'option' then 1 when 'field' then 2 when 'relation_type' then 3 when 'member' then 4 when 'space' then 5 else 6 end;

-- name: DeleteUnusedOption :execrows
delete from options o where o.id = sqlc.arg(id)::uuid and not exists (select 1 from element_values v where v.v_ref = o.id)
  and not exists (select 1 from elements e where e.state_id = o.id);

-- name: DeleteUnusedField :execrows
with gone as (delete from field_defs f where f.id = sqlc.arg(id)::uuid and not exists (select 1 from element_values v where v.field_id = f.id)
  returning f.option_set_id) delete from option_sets s using gone where s.id = gone.option_set_id;

-- name: FieldDefExists :one
select exists (select 1 from field_defs where id = sqlc.arg(id)::uuid);

-- name: DeleteUnusedRelationType :execrows
delete from relation_types t where t.id = sqlc.arg(id)::uuid and not exists (select 1 from relations r where r.type_id = t.id);

-- name: DeleteUnusedMember :execrows
delete from members m where m.id = sqlc.arg(id)::uuid and m.account_id is null
  and not exists (select 1 from elements e where e.assignee_id = m.id or e.reporter_id = m.id)
  and not exists (select 1 from comments c where c.author_id = m.id);

-- name: DeleteUnusedSpace :execrows
delete from spaces s where s.id = sqlc.arg(id)::uuid and not exists (select 1 from elements e where e.space_id = s.id);

-- name: DeleteUnusedTeam :execrows
delete from org_units t where t.id = sqlc.arg(id)::uuid and t.kind = 'team' and t.space_id is null
  and not exists (select 1 from ext_application a where a.owner_team_id = t.id);
