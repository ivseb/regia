-- name: ExistingDocs :many
select d.plan_row_key::text as row_key, d.element_id, d.status, coalesce(d.kb_page_id::text, '')::text as page_id, d.no_longer_required, d.plan_phase_id
from ext_deliverable d join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
where d.internal and d.project_id = sqlc.arg(project_id);

-- name: RoleHolders :many
-- Chi ha il ruolo sul progetto (solo persone attive; i gruppi senza controllo).
select sh.member_id, sh.group_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role)::text
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
where sh.element_id = sqlc.arg(project_id)::uuid and (sh.group_id is not null or m.status = 'active') order by coalesce(m.display_name, ''), sh.member_id;

-- name: GroupID :one
select id from groups where name = sqlc.arg(name)::text;

-- name: PhaseByName :one
select id from plan_phases where project_id = sqlc.arg(project_id) and lower(name) = lower(sqlc.arg(name)::text) order by ordinal limit 1;

-- name: SetDocPhase :exec
-- Una fase aggiunta dopo: il documento prende la sua fase.
update ext_deliverable set plan_phase_id = (select id from plan_phases where project_id = sqlc.arg(project_id)::uuid and lower(name) = lower(sqlc.arg(phase)::text) limit 1)
where element_id = sqlc.arg(element_id)::uuid and (plan_phase_id is null or plan_phase_id is distinct from (select id from plan_phases where project_id = sqlc.arg(project_id)::uuid and lower(name) = lower(sqlc.arg(phase)::text) limit 1));

-- name: AssignPage :exec
update elements set assignee_id = sqlc.arg(member_id) where id = sqlc.arg(id);

-- name: FillPageAssignee :exec
update elements set assignee_id = sqlc.arg(member_id) where id = sqlc.arg(id) and assignee_id is null;

-- name: InsertDeliverable :exec
insert into ext_deliverable (tenant_id, element_id, project_id, internal, kb_page_id, plan_row_key, plan_phase_id, author_member_id, author_group_id)
values (app_tenant(), sqlc.arg(element_id), sqlc.arg(project_id), true, sqlc.arg(page_id), sqlc.arg(row_key), sqlc.narg(phase_id), sqlc.narg(author_member_id), sqlc.narg(author_group_id));

-- name: PageStatus :one
select coalesce(o.category, '')::text as category, k.approved_version from kb_pages k
join elements e on e.tenant_id = k.tenant_id and e.id = k.element_id left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where k.element_id = sqlc.arg(page_id);

-- name: ClearNoLongerRequired :exec
update ext_deliverable set no_longer_required = false where element_id = sqlc.arg(element_id);

-- name: SetDeliverableStatus :exec
update ext_deliverable set status = sqlc.arg(status)::text,
  delivered_by = case when sqlc.arg(status)::text = 'delivered' then sqlc.narg(member_id)::uuid else delivered_by end,
  delivered_at = case when sqlc.arg(status)::text = 'delivered' then now() else delivered_at end,
  decided_by = case when sqlc.arg(status)::text = 'accepted' then sqlc.narg(member_id)::uuid when sqlc.arg(status)::text in ('pending', 'delivered') then null else decided_by end,
  decided_at = case when sqlc.arg(status)::text = 'accepted' then now() when sqlc.arg(status)::text in ('pending', 'delivered') then null else decided_at end,
  decision_note = case when sqlc.arg(note)::text <> '' then sqlc.arg(note)::text else decision_note end,
  no_longer_required = case when sqlc.arg(status)::text = 'cancelled' then sqlc.arg(no_longer)::bool else no_longer_required end
where element_id = sqlc.arg(element_id);

-- name: SetDeliverableState :exec
-- Porta l'elemento del deliverable nella fase del suo processo che ha il nome dello stato.
update elements e set state_id = o.id, resolved_at = case when o.category in ('done', 'cancelled') then coalesce(e.resolved_at, now()) else null end
from element_types t join options o on o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id and o.name = sqlc.arg(state_name)::text
where e.id = sqlc.arg(id) and t.tenant_id = e.tenant_id and t.key = sqlc.arg(type_key)::text;

-- name: DeliverableOfPage :one
select d.element_id, d.project_id, d.status, k.approved_version from ext_deliverable d
join kb_pages k on k.tenant_id = d.tenant_id and k.element_id = d.kb_page_id
where d.internal and d.kb_page_id = sqlc.arg(page_id)::uuid and d.status <> 'cancelled';

-- name: HasNoAuthor :one
select (author_member_id is null and author_group_id is null)::bool as none from ext_deliverable where element_id = sqlc.arg(element_id);

-- name: FillAuthor :exec
update ext_deliverable set author_member_id = sqlc.narg(member_id), author_group_id = sqlc.narg(group_id) where element_id = sqlc.arg(element_id);

-- name: PageHasApprover :one
select exists (select 1 from role_assignments sh
  join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'doc_approver'
  where sh.element_id = sqlc.arg(page_id)::uuid)::bool as found;
