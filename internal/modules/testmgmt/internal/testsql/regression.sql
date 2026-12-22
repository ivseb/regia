-- name: VerifiersOfChanged :many
select r.source_id::text as case_id, e.id::text as id, e.ref, e.title from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation)::text
		join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.target_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where r.target_id in (select id from elements where id = any(sqlc.arg(ids)::uuid[]) and deleted_at is null
			union select parent_id from elements where id = any(sqlc.arg(ids)::uuid[]) and parent_id is not null and deleted_at is null) order by e.number limit sqlc.arg(row_limit)::int;

-- name: VerifiersOfElements :many
select r.source_id::text as case_id, e.id::text as id, e.ref, e.title from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation)::text
		join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.target_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where r.target_id in (select id from elements where id = any(sqlc.arg(ids)::uuid[]) and deleted_at is null) order by e.number limit sqlc.arg(row_limit)::int;

-- name: CommitFilesOfOthers :many
select distinct c.element_id::text as element_id, f.path from element_commit_files f
			join element_commits c on c.tenant_id = f.tenant_id and c.service_id = f.service_id and c.sha = f.sha
			where f.path = any(sqlc.arg(paths)::text[]) and not (c.element_id = any(sqlc.arg(changed)::uuid[])) limit sqlc.arg(row_limit)::int;

-- name: CasesOfApplications :many
select element_id::text as case_id, application_id::text as application_id from ext_test_case where application_id = any(sqlc.arg(apps)::uuid[]) limit sqlc.arg(row_limit)::int;

-- name: LiveRegressionCases :many
select e.id::text as id, e.ref, e.title from elements e
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = sqlc.arg(case_type)::text
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.id = any(sqlc.arg(ids)::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(o.category, '') <> 'cancelled'
		and not exists (select 1 from test_set_items i where i.test_set_id = sqlc.arg(cycle_id)::uuid and i.test_case_id = e.id);

-- name: LastConcludedRuns :many
select distinct on (r.test_case_id) r.test_case_id::text as test_case_id, r.status, coalesce(r.completed_at, r.executed_at) as at
		from test_runs r where r.test_case_id = any(sqlc.arg(ids)::uuid[]) and (r.completed_at is not null or r.origin <> 'native')
		order by r.test_case_id, coalesce(r.completed_at, r.executed_at) desc nulls last;

-- name: OpenBugsOfCases :many
select r.source_id::text as case_id, b.id::text as id, b.ref, b.title from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation)::text
		join elements b on b.tenant_id = r.tenant_id and b.id = r.target_id and b.deleted_at is null and (b.confidential_root_id is null or conf_viewer_ok(b.confidential_root_id))
		join element_types t on t.tenant_id = b.tenant_id and t.id = b.type_id and t.key = 'bug'
		join spaces sp on sp.tenant_id = b.tenant_id and sp.id = b.space_id
		left join options o on o.tenant_id = b.tenant_id and o.id = b.state_id
		where r.source_id = any(sqlc.arg(ids)::uuid[]) and coalesce(o.category, '') not in ('done', 'cancelled')
		order by b.created_at desc;

-- name: SupersedeProposals :exec
update test_regression_proposals set status = 'superseded', decided_at = now()
		where cycle_id = sqlc.arg(cycle_id)::uuid and created_by = sqlc.arg(member_id)::uuid and status = 'proposed';

-- name: InsertProposal :one
insert into test_regression_proposals (tenant_id, cycle_id, case_id, position, score, reasons, ai, ai_reason, created_by)
			values (app_tenant(), sqlc.arg(cycle_id)::uuid, sqlc.arg(case_id)::uuid, sqlc.arg(position)::int, sqlc.arg(score)::int, sqlc.arg(reasons)::jsonb, sqlc.arg(ai)::bool, sqlc.arg(ai_reason)::text, sqlc.arg(member_id)::uuid) returning id::text as id, status, created_at;

-- name: OpenProposals :many
select p.id::text as id, p.case_id::text as case_id, coalesce(e.ref, '')::text as ref, coalesce(e.title, '')::text as title, p.score, p.reasons, p.ai, p.ai_reason, p.status, p.created_at
		from test_regression_proposals p
		left join elements e on e.tenant_id = p.tenant_id and e.id = p.case_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where p.cycle_id = sqlc.arg(cycle_id)::uuid and p.created_by = sqlc.arg(member_id)::uuid and p.status = 'proposed' order by p.position;

-- name: DecideProposal :exec
update test_regression_proposals set status = sqlc.arg(status)::text, error = sqlc.narg(error)::text, decided_at = now()
			where id::text = sqlc.arg(id)::text and created_by = sqlc.arg(member_id)::uuid and status = 'proposed';
