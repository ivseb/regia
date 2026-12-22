-- name: BudgetCheckProcess :one
select p.key::text as key, p.name, coalesce(c.id::text, '')::text as current_version_id,
    exists (select 1 from process_versions d where d.process_id = p.id and d.status = 'draft') as has_draft
from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
left join process_versions c on c.process_id = p.id and c.status = 'published'
where v.id = @version_id::uuid;
