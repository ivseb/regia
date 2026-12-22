-- name: CountLanguageRows :one
select count(*) from tenant_language;

-- name: CountModuleRows :one
select count(*) from tenant_modules;

-- name: CountMembersAndInvitations :one
select (select count(*) from members) + (select count(*) from invitations);

-- name: CountActiveTeams :one
select count(*) from org_units where kind = 'team' and not archived;

-- name: CountActiveSpaces :one
select count(*) from spaces where not archived;

-- name: CountSpacesWithoutLead :one
select (select count(*) from spaces where not archived and kind = 'knowledge' and lead_id is null)
+ (select count(*) from org_units where kind = 'team' and not archived and space_id is not null and manager_id is null);

-- name: CountKnowledgeSpacesWithoutLead :one
select count(*) from spaces where not archived and kind = 'knowledge' and lead_id is null;

-- name: CountDeliveryTeamsWithoutLead :one
select count(*) from org_units where kind = 'team' and not archived and space_id is not null and manager_id is null;

-- name: CountAdaptedRequestProcesses :one
select count(*) from process_versions v join process_definitions d on d.id = v.process_id
join element_types t on t.id = d.type_id where t.key = 'business_request' and v.status = 'published' and v.number > 1;

-- name: CountReviewTypesAndPolicies :one
select (select count(*) from review_types where not archived) + (select count(*) from approval_policies where active and stage not like '@%');

-- name: CountActiveBodies :one
select count(*) from governance_bodies where not archived;

-- name: CountBodiesWithSeveralMembers :one
select count(*) from (select body_id from governance_body_members group by body_id having count(*) > 1) x;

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
