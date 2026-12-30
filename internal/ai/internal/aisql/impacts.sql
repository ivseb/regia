-- name: SupersedeImpactProposals :exec
update impact_ai_proposals set status = 'superseded', decided_at = now()
where request_id = $1 and (created_by = $2 or at_submit) and status = 'proposed' and not sources @> '[{"kind":"discovery"}]';

-- name: RequestImpactApplications :many
select x.application_id::text as application_id, coalesce(op.category, '') = 'cancelled' as cancelled
from ext_impact x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options op on op.tenant_id = e.tenant_id and op.id = e.state_id
where x.request_id = $1 order by e.number;

-- name: RequestingUnitName :one
select coalesce(u.name, '')::text as name from ext_demand d left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
where d.element_id = $1;

-- name: RequestRequester :one
select m.id::text as id, m.display_name from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
where sh.element_id = sqlc.arg(element_id)::uuid limit 1;

-- name: ApplicationCapabilities :many
select r.source_id::text as source_id, c.title from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.ea_category = 'capability'
join elements c on c.tenant_id = r.tenant_id and c.id = r.target_id and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id))
where r.source_id = any(sqlc.arg(application_ids)::uuid[]) order by c.title;

-- name: ApplicationDependencies :many
select r.source_id::text as source_id, r.target_id::text as target_id from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and (rt.key = 'depends_on' or rt.ea_category = 'dependency')
where r.source_id = any(sqlc.arg(application_ids)::uuid[]) and r.target_id = any(sqlc.arg(application_ids)::uuid[]) and r.source_id <> r.target_id;

-- name: RequestAssets :many
select a.id::text as id, a.title from relations c
join relation_types rt on rt.tenant_id = c.tenant_id and rt.id = c.type_id and rt.key = 'concerns'
join elements a on a.tenant_id = c.tenant_id and a.id = c.target_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
where c.source_id = $1 order by a.title;

-- name: AssetComponents :many
select comp.target_id::text as target_id, rt.key from relations comp
join relation_types rt on rt.tenant_id = comp.tenant_id and rt.id = comp.type_id and rt.key in ('composed_of', 'uses')
where comp.source_id = $1;

-- name: RequestHasImpacts :one
select exists (select 1 from ext_impact x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	where x.request_id = $1);

-- name: SimilarRequestsOfRequester :many
select e.id::text as id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
where sh.member_id = sqlc.arg(member_id)::uuid and e.id <> sqlc.arg(request_id)
	and exists (select 1 from ext_impact x join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) where x.request_id = e.id)
order by e.created_at desc limit 5;

-- name: SimilarRequestsOfUnit :many
select e.id::text as id from ext_demand d
join ext_demand d2 on d2.tenant_id = d.tenant_id and d2.requesting_unit_id = d.requesting_unit_id and d2.element_id <> d.element_id
join elements e on e.tenant_id = d2.tenant_id and e.id = d2.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
where d.element_id = $1
	and exists (select 1 from ext_impact x join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) where x.request_id = e.id)
order by e.created_at desc limit 5;

-- name: SimilarRequestImpactApplications :many
select x.application_id::text as application_id from ext_impact x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options op on op.tenant_id = e.tenant_id and op.id = e.state_id
where x.request_id = $1 and coalesce(op.category, '') <> 'cancelled' order by e.number;

-- name: OpenImpactProposals :many
select p.id::text as id, p.application_id::text as application_id, e.ref, e.title, a.code, t.name as team,
	p.change_kind, p.reason, p.confidence, p.sources, p.status, p.origin, p.at_submit, p.changes, p.impact_id, coalesce(p.error, '')::text as error, p.created_at
from impact_ai_proposals p
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = p.tenant_id and e.id = p.application_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where p.request_id = $1 and (p.created_by = $2 or p.at_submit) and p.status = 'proposed'
	-- Della stessa applicazione vale la proposta nata in Discovery, che poggia su ciò che le persone hanno controllato.
	and (p.sources @> '[{"kind":"discovery"}]' or not exists (select from impact_ai_proposals o where o.request_id = p.request_id and o.application_id = p.application_id
		and o.sources @> '[{"kind":"discovery"}]' and (o.status = 'proposed' or o.decided_at > p.created_at)))
order by p.created_at, p.position;

-- name: InsertImpactProposal :one
-- La sintesi delle modifiche passa alla proposta nuova della stessa applicazione: può averla scritta una persona.
insert into impact_ai_proposals (tenant_id, request_id, application_id, position, change_kind, reason, confidence, sources, origin, at_submit, created_by, changes)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, coalesce((select o.changes from impact_ai_proposals o
	where o.request_id = $1 and o.application_id = $2 and o.changes <> '' order by o.created_at desc limit 1), ''))
returning id::text as id, status, created_at, changes;

-- name: WriteImpactChanges :exec
update impact_ai_proposals set changes = sqlc.arg(changes) where id = sqlc.arg(id) and status = 'proposed';

-- name: DecideImpactProposal :exec
update impact_ai_proposals set status = sqlc.arg(status), impact_id = sqlc.narg(impact_id), error = sqlc.narg(error), decided_at = now()
where id = sqlc.arg(id) and (created_by = sqlc.arg(member_id) or at_submit) and status = 'proposed';

-- name: BacktestRequests :many
select r.id::text as id from elements r
join element_types t on t.tenant_id = r.tenant_id and t.id = r.type_id and t.key = 'business_request'
where r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id)) and not r.is_draft and exists (select 1 from ext_impact x
	join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	left join options op on op.tenant_id = e.tenant_id and op.id = e.state_id
	where x.request_id = r.id and coalesce(op.category, '') <> 'cancelled')
order by r.created_at desc, r.number desc limit $1;

-- name: ElementRefAndTitle :one
select e.ref, e.title from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1;

-- name: SupersedeMCPImpactProposals :execrows
update impact_ai_proposals set status = 'superseded', decided_at = now()
where request_id = $1 and created_by = $2 and status = 'proposed' and origin = 'mcp';

-- name: ProposeImpactFromDiscovery :exec
-- Un'applicazione da creare o cambiare trovata in una Discovery. La decide chi fa l'analisi della richiesta, come le proposte
-- nate all'invio; non si ripete se l'applicazione ha già un impatto o la stessa proposta.
insert into impact_ai_proposals (tenant_id, request_id, application_id, position, change_kind, reason, confidence, sources, origin, at_submit, created_by)
select app_tenant(), sqlc.arg(request_id), sqlc.arg(application_id), sqlc.arg(position), sqlc.arg(change_kind), sqlc.arg(reason), 'medium', '[{"kind":"discovery"}]', 'regia', true, sqlc.arg(created_by)
where not exists (select from impact_ai_proposals p where p.request_id = sqlc.arg(request_id) and p.application_id = sqlc.arg(application_id)
		and p.status <> 'superseded' and p.sources @> '[{"kind":"discovery"}]')
	and not exists (select from ext_impact x where x.request_id = sqlc.arg(request_id) and x.application_id = sqlc.arg(application_id));
