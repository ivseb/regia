-- name: InsertAcceptanceRecord :exec
insert into acceptance_records(tenant_id,request_id,cycle_id,review)
 values(app_tenant(),sqlc.arg(request_id)::uuid,sqlc.arg(cycle_id)::uuid,sqlc.arg(review)::jsonb) on conflict do nothing;

-- name: SetAcceptanceSnapshot :exec
update test_sets set acceptance_snapshot = sqlc.arg(snapshot)::jsonb, acceptance_snapshot_at = now() where id::text = sqlc.arg(cycle_id)::text;

-- name: CycleOfAcceptanceRequest :one
select id::text from test_sets where acceptance_request_id::text = sqlc.arg(request_id)::text;

-- name: AcceptanceNote :one
select acceptance_note from test_sets where id::text = $1;

-- name: ReviewCases :many
select coalesce(c.ref, i.test_key)::text as key, (coalesce(c.title, i.test_name) || case when i.variant='' then '' else ' · '||i.variant end)::text as title, i.status,
			(select count(*) from test_defects d where d.open and sqlc.arg(cycle_id)::uuid = any(d.test_set_ids) and d.element_id is not null
			   and exists (select 1 from test_run_steps rs join test_runs r on r.tenant_id = rs.tenant_id and r.id = rs.run_id where r.item_id = i.id and rs.bug_id = d.element_id)) as defects
			, coalesce(last_run.case_version,0)::int as revision, coalesce(last_run.id::text,'')::text as run_id, coalesce(cs.name,'')::text as case_state, coalesce(x.steps_version,0)::int as library_revision
		from test_set_items i
        left join lateral (select case_version,id from test_runs r where r.tenant_id=i.tenant_id and r.item_id=i.id and r.completed_at is not null order by r.completed_at desc,r.id desc limit 1) last_run on true
		left join elements c on c.tenant_id = i.tenant_id and c.id = i.test_case_id
		left join options cs on cs.tenant_id = c.tenant_id and cs.id = c.state_id
		left join ext_test_case x on x.tenant_id = c.tenant_id and x.element_id = c.id
		where i.test_set_id = sqlc.arg(cycle_id)::uuid order by i.position, i.test_key,i.variant;

-- name: ReviewDefects :many
select coalesce(e.ref, d.external_id)::text as key, d.summary, d.severity from test_defects d
		left join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
		where d.open and sqlc.arg(cycle_id)::uuid = any(d.test_set_ids) order by case d.severity when 'critical' then 0 when 'high' then 1 when 'medium' then 2 when 'low' then 3 else 4 end, d.first_seen_at,d.id;

-- name: ReviewObligations :one
select coalesce(json_agg(row),'[]')::json as obligations from (
 select w.name,t.mandatory,coalesce(s.acceptance_status,'missing') as status,m.display_name as signer
 from acceptance_targets t join org_units w on w.id=t.program_id join members m on m.id=t.signer_id
 left join test_sets s on s.id=t.cycle_id where t.anchor_id in(select anchor_id from acceptance_targets where cycle_id=sqlc.arg(cycle_id)::uuid)
 order by w.name) row;

-- name: AcceptanceSnapshotOf :one
select acceptance_snapshot, acceptance_snapshot_at from test_sets where id::text = $1;

-- name: ArchivedAcceptance :one
select a.review,a.created_at,r.status from acceptance_records a join approval_requests r on r.id=a.request_id
 where a.request_id::text=$1;
