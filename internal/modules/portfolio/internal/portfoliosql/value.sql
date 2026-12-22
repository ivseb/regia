-- name: DecideValueByApproval :one
update value_observations set decision=sqlc.arg(decision),decided_by=sqlc.arg(decided_by)::uuid,decided_at=now() where approval_id=sqlc.arg(approval_id)::uuid and decided_at is null returning request_id::text as request_id,checkpoint;

-- name: LockRequest :exec
select id from elements where id=sqlc.arg(id)::uuid for update;

-- name: SponsorAndProduction :one
select exists(select 1 from role_assignments sh join roles sr on sr.tenant_id=sh.tenant_id and sr.id=sh.role_id where sh.tenant_id=e.tenant_id and sh.element_id=e.id and sr.key='sponsor' and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid))::boolean as sponsor,
case when true then (select first_day::text from first_production where request_id=e.id) end as production from elements e where e.id=sqlc.arg(request_id)::uuid;

-- name: ValuePlanJSON :one
select (select jsonb_build_object('metric',v.metric,'unit',v.unit,'owner',v.owner_id,'owner_name',m.display_name,'baseline',v.baseline,'target',v.target,'source',v.source,'start',coalesce(v.start_on,sqlc.narg(production)::text::date),'origin',v.origin,'revision',v.revision,
 'steps',(select jsonb_agg(jsonb_build_object('day',c.n,'due',coalesce(v.start_on,sqlc.narg(production)::text::date)+c.n,'ready',coalesce(v.start_on,sqlc.narg(production)::text::date)+c.n<=current_date,
 'approval_id',o.approval_id,'mine',o.author_id=sqlc.arg(member_id)::uuid,'actual',o.actual,'evidence',o.evidence,'decision',o.decision,'author',u.display_name,'created',o.created_at,'decider',d.display_name,'decided',o.decided_at) order by c.n)
 from (values(30),(60),(90)) c(n) left join value_observations o on o.tenant_id=v.tenant_id and o.request_id=v.request_id and o.checkpoint=c.n
 left join members u on u.tenant_id=v.tenant_id and u.id=o.author_id left join members d on d.tenant_id=v.tenant_id and d.id=o.decided_by))
 from value_plans v join members m on m.tenant_id=v.tenant_id and m.id=v.owner_id where request_id=sqlc.arg(request_id)::uuid)::jsonb as plan;

-- name: SaveValuePlan :execrows
insert into value_plans(tenant_id,request_id,metric,unit,source,baseline,target,owner_id,start_on,origin)
 select app_tenant(),sqlc.arg(request_id)::uuid,sqlc.arg(metric)::text,sqlc.arg(unit)::text,sqlc.arg(source)::text,sqlc.narg(baseline),sqlc.narg(target),sqlc.arg(owner_id)::uuid,sqlc.narg(start_on)::text::date,sqlc.arg(origin)::text from members where id=sqlc.arg(owner_id)::uuid and status='active' and (sqlc.arg(revision)::int=0 or exists(select 1 from value_plans where request_id=sqlc.arg(request_id)::uuid and revision=sqlc.arg(revision)::int))
 on conflict(tenant_id,request_id) do update set metric=excluded.metric,unit=excluded.unit,source=excluded.source,baseline=excluded.baseline,target=excluded.target,owner_id=excluded.owner_id,start_on=excluded.start_on,origin=excluded.origin,revision=value_plans.revision+1
 where value_plans.revision=sqlc.arg(revision)::int and not exists(select 1 from value_observations where request_id=sqlc.arg(request_id)::uuid);

-- name: RecordObservation :execrows
insert into value_observations(tenant_id,request_id,checkpoint,actual,evidence,author_id)
 select tenant_id,request_id,sqlc.arg(checkpoint)::int,sqlc.narg(actual),sqlc.arg(evidence)::text,sqlc.arg(author_id)::uuid from value_plans where request_id=sqlc.arg(request_id)::uuid and (owner_id=sqlc.arg(author_id)::uuid or sqlc.arg(as_admin)::boolean) and revision=sqlc.arg(revision)::int and coalesce(start_on,sqlc.narg(production)::text::date)+sqlc.arg(checkpoint)::int<=current_date on conflict do nothing;

-- name: StartValuePlanAt :exec
update value_plans set start_on=coalesce(start_on,sqlc.narg(production)::text::date) where request_id=sqlc.arg(request_id)::uuid;

-- name: LinkObservationApproval :exec
update value_observations set approval_id=sqlc.arg(approval_id)::uuid where request_id=sqlc.arg(request_id)::uuid and checkpoint=sqlc.arg(checkpoint)::int;

-- name: ObservationState :one
select exists(select 1 from value_observations where request_id=sqlc.arg(request_id)::uuid and checkpoint=sqlc.arg(checkpoint)::int and author_id=sqlc.arg(member_id)::uuid)::boolean as personal,
 exists(select 1 from value_observations where request_id=sqlc.arg(request_id)::uuid and checkpoint=sqlc.arg(checkpoint)::int and approval_id is not null)::boolean as managed;

-- name: DecideObservation :execrows
update value_observations set decision=sqlc.arg(decision),decided_by=sqlc.arg(member_id)::uuid,decided_at=now() where request_id=sqlc.arg(request_id)::uuid and checkpoint=sqlc.arg(checkpoint)::int and decided_at is null;

-- name: MyCheckpoints :many
select e.id::text as id,e.ref::text as key,v.metric,n.day::int as day, (coalesce(v.start_on,f.first_day)+n.day)::text as due,(o.actual is not null)::boolean as review
 from value_plans v join elements e on e.id=v.request_id and e.tenant_id=v.tenant_id and e.deleted_at is null
 cross join (values(30),(60),(90)) n(day)
 left join first_production f on f.request_id=v.request_id and f.tenant_id=v.tenant_id and v.start_on is null
 left join value_observations o on o.tenant_id=v.tenant_id and o.request_id=v.request_id and o.checkpoint=n.day
 where coalesce(v.start_on,f.first_day)+n.day<=current_date and ((o.actual is null and v.owner_id=sqlc.arg(member_id)::uuid) or (o.actual is not null and o.decision='' and exists(select 1 from role_assignments sh join roles sr on sr.tenant_id=sh.tenant_id and sr.id=sh.role_id where sh.tenant_id=e.tenant_id and sh.element_id=e.id and sr.key='sponsor' and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid)))) order by 5,e.ref;
