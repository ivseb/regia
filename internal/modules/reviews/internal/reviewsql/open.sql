-- name: AdvisoryLock :exec
select pg_advisory_xact_lock(hashtextextended(sqlc.arg(lock_key)::text, 7));

-- name: ActiveReviewOf :one
select element_id, stage from ext_review
where review_type_id = $1 and coalesce(impact_id, work_package_id, request_id, project_id) = sqlc.arg(subject)::uuid
  and superseded_by is null and stage <> 'cancelled';

-- name: WorkPackageApplicationTitle :one
select ap.title from ext_work_package x
left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
where x.element_id = $1;

-- name: ImpactApplicationTitle :one
select ap.title from ext_impact x
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
where x.element_id = $1;

-- name: SupersedeReview :exec
update ext_review set superseded_by = sqlc.arg(superseded_by)::uuid where element_id = $1;

-- name: InsertReview :exec
insert into ext_review (tenant_id, element_id, review_type_id, unit_id, template_id, request_id, impact_id,
  project_id, work_package_id, mandatory, opened_by_rule, compile_due_on)
values (app_tenant(), sqlc.arg(element_id), sqlc.arg(review_type_id), sqlc.narg(unit_id), sqlc.arg(template_id), sqlc.narg(request_id), sqlc.narg(impact_id),
  sqlc.narg(project_id), sqlc.narg(work_package_id), sqlc.arg(mandatory), sqlc.narg(opened_by_rule), sqlc.narg(compile_due_on)::date);

-- name: RoleHolders :many
select sh.member_id, sh.group_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = sqlc.arg(element_id)::uuid and r.key = sqlc.arg(role)::text and (sh.member_id is not null or sh.group_id is not null);

-- name: AssignRole :execrows
insert into role_assignments (tenant_id, element_id, role_id, member_id, group_id)
select app_tenant(), sqlc.arg(element_id)::uuid, r.id, sqlc.narg(member_id)::uuid, sqlc.narg(group_id)::uuid from roles r where r.key = sqlc.arg(role)::text on conflict do nothing;

-- name: AssignUnitRole :execrows
insert into role_assignments (tenant_id, element_id, role_id, holder_unit_id)
select app_tenant(), sqlc.arg(element_id)::uuid, r.id, sqlc.arg(unit_id)::uuid from roles r where r.key = sqlc.arg(role)::text on conflict do nothing;

-- name: FallbackOwnedReviews :many
-- Le valutazioni del progetto non ancora iniziate la cui compilazione è toccata a chi le ha aperte, perché nessuno
-- aveva ancora uno dei ruoli previsti dal tipo.
select x.element_id::text as review_id, coalesce(x.work_package_id::text, '')::text as work_package_id, t.owner_roles, e.reporter_id::text as opener_id
from ext_review x
join review_types t on t.tenant_id = x.tenant_id and t.id = x.review_type_id
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join role_assignments sh on sh.tenant_id = x.tenant_id and sh.element_id = x.element_id and sh.member_id = e.reporter_id
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(owner_role)::text
where x.project_id = sqlc.arg(project_id)::uuid and x.superseded_by is null and o.category = 'todo'
order by e.number;

-- name: RemoveMemberRole :exec
delete from role_assignments sh using roles r
where r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role)::text
  and sh.element_id = sqlc.arg(element_id)::uuid and sh.member_id = sqlc.arg(member_id)::uuid;

-- name: OwnerAndCompilerHolders :many
select sh.member_id, sh.group_id from role_assignments sh
join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id
where sh.element_id = sqlc.arg(element_id)::uuid and ro.key = any(sqlc.arg(roles)::text[]);

-- name: SectionAssignments :many
select section_key, member_id::text as member_id from questionnaire_assignments where review_id = $1;

-- name: SectionAssignmentsWithNames :many
select a.section_key as section, a.member_id::text as member_id, m.display_name as name from questionnaire_assignments a
join members m on m.tenant_id = a.tenant_id and m.id = a.member_id where a.review_id = $1 order by a.section_key;

-- name: DeleteSectionAssignment :exec
delete from questionnaire_assignments where review_id = $1 and section_key = $2;

-- name: UpsertSectionAssignment :exec
insert into questionnaire_assignments (tenant_id, review_id, section_key, member_id, assigned_by)
values (app_tenant(), $1, $2, $3, sqlc.narg(assigned_by)) on conflict (tenant_id, review_id, section_key)
do update set member_id = excluded.member_id, assigned_by = excluded.assigned_by, assigned_at = now();

-- name: ReviewParentImpactIDs :many
select x.element_id::text from scope_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.request_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number;

-- name: ReviewParentWorkPackageIDs :many
select x.element_id::text from ext_work_package x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.project_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number;

-- name: OpenReviewsOfSubject :many
select x.element_id::text as id, t.key, t.id::text as type_id, t.name from ext_review x
join review_types t on t.tenant_id = x.tenant_id and t.id = x.review_type_id
where coalesce(x.impact_id, x.work_package_id, x.request_id, x.project_id) = sqlc.arg(subject)::uuid
  and x.superseded_by is null and x.stage not in ('concluded','cancelled') and x.opened_by_rule is not null
order by x.element_id;
