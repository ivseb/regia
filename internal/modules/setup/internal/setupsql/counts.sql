-- name: CountModuleRows :one
select count(*) from tenant_modules;

-- name: CountMembersAndInvitations :one
select (select count(*) from members) + (select count(*) from invitations);

-- name: CountActiveTeams :one
select count(*) from org_units where kind = 'team' and not archived;

-- name: HasDepartments :one
select exists (select 1 from org_units where kind in ('division', 'department') and not archived);

-- name: CountActiveSpaces :one
select count(*) from spaces where not archived;

-- name: CountKnowledgeSpacesWithoutLead :one
select count(*) from spaces where not archived and kind = 'knowledge' and lead_id is null;

-- name: CountDeliveryTeamsWithoutLead :one
select count(*) from org_units where kind = 'team' and not archived and space_id is not null and manager_id is null;

-- name: CountActiveBodies :one
select count(*) from governance_bodies where not archived;

-- name: CountBodiesToStaff :one
select count(*) from governance_bodies b where not b.archived
and (select count(*) from governance_body_members m where m.tenant_id = b.tenant_id and m.body_id = b.id) < 2;

-- name: CountOpenFiscalYears :one
select count(*) from fiscal_years where status = 'open';

-- name: CountUnverifiedFrameworks :one
select count(*) from frameworks f where f.owner_tenant_id = app_tenant() and f.starter is not null
and not exists (select 1 from setup_applied_models a where a.kind = 'catalog' and a.key = f.key and a.verified_at is not null);

-- name: HasWork :one
select exists (select 1 from elements where deleted_at is null);

-- name: CountPublishedFrameworks :one
select count(distinct f.id) from frameworks f join framework_versions v on v.framework_id = f.id
where f.owner_tenant_id = app_tenant() and v.status = 'published';

-- name: CountCodeIntegrations :one
select count(*) from integrations where active and kind in ('github', 'gitea', 'gitlab');

-- name: CountBusinessRequests :one
select count(*) from elements e join element_types t on t.id = e.type_id where t.key = 'business_request';

-- name: CountStandardMembers :one
select count(*) from members where status in ('active','invited') and member_type = 'standard';

-- name: CountInvitations :one
select count(*) from invitations;

-- name: CountOrgUnits :one
select count(*) from org_units;

-- name: CountTeamsWithoutMembers :one
select count(*) from org_units t where t.kind = 'team' and not t.archived and not exists
(select 1 from unit_members m where m.unit_id = t.id);

-- name: CountTeamsWithoutSpace :one
select count(*) from org_units where kind = 'team' and not archived and space_id is null;

-- name: CountPublishedVersionsAfterFirst :one
select count(*) from process_versions where status = 'published' and number > 1;

-- name: CountElementTypes :one
select count(*) from element_types;

-- name: CountActiveReviewTeams :one
select count(*) from org_units u where not u.archived
and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id);

-- name: CountActiveReviewTypes :one
select count(*) from review_types where not archived;

-- name: CountActivePolicies :one
select count(*) from approval_policies where active and stage not like '@%';

-- name: CountAdviceAreas :one
select (count(*) filter (where needed))::int as needed, (count(*) filter (where needed and unit_id is null))::int as unassigned from advice_areas;

-- name: CountReviewTeamsWithoutMembers :one
select count(*) from org_units u where not u.archived
and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id)
and not exists (select 1 from unit_members m where m.tenant_id = u.tenant_id and m.unit_id = u.id
  and (m.valid_to is null or m.valid_to >= current_date));

-- name: LastAppliedModel :one
select coalesce((select key from setup_applied_models where kind = 'model' order by applied_at desc limit 1), '')::text;

-- name: ReviewedSteps :many
select step from setup_reviewed_steps;

-- name: IsClosed :one
select exists (select 1 from setup_state);

-- name: CloseSetup :exec
insert into setup_state (tenant_id, closed_by) values (app_tenant(), sqlc.arg(member_id)::uuid)
on conflict (tenant_id) do update set closed_by = excluded.closed_by, closed_at = now();

-- name: ReopenSetup :exec
delete from setup_state;

-- name: ReviewStep :exec
insert into setup_reviewed_steps (tenant_id, step, reviewed_by) values (app_tenant(), sqlc.arg(step), sqlc.arg(member_id)::uuid)
on conflict (tenant_id, step) do update set reviewed_by = excluded.reviewed_by, reviewed_at = now();

-- name: UnreviewStep :exec
delete from setup_reviewed_steps where step = sqlc.arg(step);

-- name: RequestReviewTypeKeys :many
select key from review_types where not archived and scope in ('request', 'impact');

-- name: IsUnused :one
select (not exists (select from elements)
  and not exists (select from fiscal_years)
  and (select count(*) from members) + (select count(*) from invitations) <= 1)::boolean as unused;

-- name: CopiedConfiguration :many
select 'type'::text as kind, key::text as key, name::text as name, false as unverified from element_types where archived_at is null
union all select 'field', key, name, false from field_defs where not archived
union all select 'process', key, name, false from process_definitions where not archived
union all select 'unit', id::text, name, false from org_units where not archived and kind <> 'company'
union all select 'work_space', key, name, false from spaces where not archived
union all select 'body', id::text, name, false from governance_bodies where not archived
union all select 'review_type', key, name, false from review_types where not archived
union all select 'catalog', key, name, starter is not null from frameworks where owner_tenant_id = app_tenant()
union all select 'approval_policy', id::text, name, false from approval_policies where active
union all select 'plan_template', key, name, false from plan_templates where not archived
union all select 'document_plan', key, name, false from document_plan_rows where not archived
union all select 'gate_rule', environment, environment, false from gate_policies
union all select 'waiver_class', key, name, false from waiver_classes where not archived;

-- name: UnstaffedBodies :many
select b.name from governance_bodies b where not b.archived
and (select count(*) from governance_body_members m where m.tenant_id = b.tenant_id and m.body_id = b.id) < 2 order by lower(b.name);
