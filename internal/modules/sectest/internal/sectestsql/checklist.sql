-- name: ChecklistExists :one
select exists (select 1 from security_test_checklist where test_element_id = sqlc.arg(test_id));

-- name: TestKindAndWindow :one
select kind, window_from from ext_security_test where element_id = sqlc.arg(test_id);

-- name: ChecklistOwner :one
-- Il primo responsabile del test, per ordine di identificativo.
select sh.member_id from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = sqlc.arg(test_id)::uuid and r.key = sqlc.arg(role)::text and sh.member_id is not null order by sh.member_id limit 1;

-- name: InsertChecklistItem :exec
insert into security_test_checklist (tenant_id, test_element_id, ordinal, item, responsible_id, due_on)
values (app_tenant(), sqlc.arg(test_id), sqlc.arg(ordinal), sqlc.arg(item), sqlc.narg(responsible_id), sqlc.narg(due_on));

-- name: ChecklistRows :many
select c.ordinal, c.item, c.responsible_id, rm.display_name as responsible, c.due_on, c.done, dm.display_name as done_by, c.done_at, c.note
from security_test_checklist c
left join members rm on rm.tenant_id = c.tenant_id and rm.id = c.responsible_id
left join members dm on dm.tenant_id = c.tenant_id and dm.id = c.done_by
where c.test_element_id = sqlc.arg(test_id) order by c.ordinal;

-- name: AppendChecklistItem :exec
-- La nuova voce prende il numero dopo l'ultimo, anche se qualcuna è stata tolta.
insert into security_test_checklist (tenant_id, test_element_id, ordinal, item, responsible_id, due_on)
select app_tenant(), sqlc.arg(test_id), coalesce(max(ordinal), 0) + 1, sqlc.arg(item), sqlc.narg(responsible_id)::uuid, sqlc.narg(due_on) from security_test_checklist where test_element_id = sqlc.arg(test_id);

-- name: TestStage :one
select stage from ext_security_test where element_id = sqlc.arg(test_id);

-- name: ChecklistItemForUpdate :one
select done from security_test_checklist where test_element_id = sqlc.arg(test_id) and ordinal = sqlc.arg(ordinal) for update;

-- name: SetChecklistNote :exec
update security_test_checklist set note = sqlc.arg(note) where test_element_id = sqlc.arg(test_id) and ordinal = sqlc.arg(ordinal);

-- name: SetChecklistText :exec
update security_test_checklist set item = sqlc.arg(item) where test_element_id = sqlc.arg(test_id) and ordinal = sqlc.arg(ordinal);

-- name: SetChecklistResponsible :exec
update security_test_checklist set responsible_id = sqlc.narg(responsible_id)::uuid where test_element_id = sqlc.arg(test_id) and ordinal = sqlc.arg(ordinal);

-- name: SetChecklistDue :exec
update security_test_checklist set due_on = sqlc.narg(due_on) where test_element_id = sqlc.arg(test_id) and ordinal = sqlc.arg(ordinal);

-- name: CheckChecklistItem :exec
update security_test_checklist set done = true, done_by = sqlc.narg(member_id)::uuid, done_at = now() where test_element_id = sqlc.arg(test_id) and ordinal = sqlc.arg(ordinal);

-- name: UncheckChecklistItem :exec
update security_test_checklist set done = false, done_by = null, done_at = null where test_element_id = sqlc.arg(test_id) and ordinal = sqlc.arg(ordinal);

-- name: RemoveChecklistItem :one
delete from security_test_checklist where test_element_id = sqlc.arg(test_id) and ordinal = sqlc.arg(ordinal) returning item;

-- name: CountOpenChecklist :one
select count(*) from security_test_checklist where test_element_id = sqlc.arg(test_id) and not done;
