-- Con le politiche di visibilità, un confronto diretto con coalesce può costringere
-- Postgres a rileggere gli elementi dell'intera organizzazione per ogni valutazione.
-- OFFSET 0 conserva le chiavi calcolate come colonne. Le letture laterali per chiave
-- primaria restano puntuali anche quando la coda contiene solo poche valutazioni.
-- Le due query hanno le stesse colonne (e quindi lo stesso tipo di riga).

-- name: SummariesOfSubject :many
select e.id, e.ref::text as key, e.title, rt.key as type_key, rt.name as type_name, rt.scope, x.mandatory, coalesce(t.name, aa.name, '')::text as team, (x.unit_id is null)::bool as unassigned, x.stage,
       coalesce(o.name, '') as state, coalesce(o.category, '') as state_category, re.ref::text as request_key, re.title as request_title,
       case when ie.id is null then null else ie.ref end as impact_key, (case when true then ap.title end) as application,
       x.due_on, x.compile_due_on, (x.paused_on is not null)::bool as paused, x.outcome_label, x.outcome_polarity, x.required_total, x.required_missing,
       (x.superseded_by is not null)::bool as superseded, e.created_at, (x.project_id is not null)::bool as on_project,
       (x.dispute_at is not null and x.dispute_decided_at is null)::bool as dispute_open
from ext_review x
join lateral (select e.id,e.ref,e.title,e.space_id,e.state_id,e.created_at,e.number,e.tenant_id from elements e
	where e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) limit 1) e on true
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.unit_id
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
cross join lateral (select coalesce(x.request_id, x.project_id) as id offset 0) re_key
join lateral (select re.id,re.ref,re.title,re.space_id,re.tenant_id from elements re
	where (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = re_key.id limit 1) re on true
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
cross join lateral (select coalesce(x.impact_id, x.work_package_id) as id offset 0) ie_key
left join lateral (select ie.id,ie.ref,ie.number,ie.space_id,ie.tenant_id from elements ie
	where (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and ie.tenant_id = x.tenant_id and ie.id = ie_key.id limit 1) ie on true
left join spaces is_ on is_.tenant_id = ie.tenant_id and is_.id = ie.space_id
left join ext_impact xi on xi.tenant_id = x.tenant_id and xi.element_id = x.impact_id
left join ext_work_package xw on xw.tenant_id = x.tenant_id and xw.element_id = x.work_package_id
cross join lateral (select coalesce(xi.application_id, xw.application_id) as id offset 0) ap_key
left join lateral (select ap.title from elements ap
	where (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = ap_key.id limit 1) ap on true
where (x.request_id = sqlc.arg(subject)::uuid or x.impact_id = sqlc.arg(subject)::uuid or x.project_id = sqlc.arg(subject)::uuid or x.work_package_id = sqlc.arg(subject)::uuid)
order by x.superseded_by is not null, coalesce(ie.number, 0), rt.name, e.number desc;

-- name: SummariesByIDs :many
select e.id, e.ref::text as key, e.title, rt.key as type_key, rt.name as type_name, rt.scope, x.mandatory, coalesce(t.name, aa.name, '')::text as team, (x.unit_id is null)::bool as unassigned, x.stage,
       coalesce(o.name, '') as state, coalesce(o.category, '') as state_category, re.ref::text as request_key, re.title as request_title,
       case when ie.id is null then null else ie.ref end as impact_key, (case when true then ap.title end) as application,
       x.due_on, x.compile_due_on, (x.paused_on is not null)::bool as paused, x.outcome_label, x.outcome_polarity, x.required_total, x.required_missing,
       (x.superseded_by is not null)::bool as superseded, e.created_at, (x.project_id is not null)::bool as on_project,
       (x.dispute_at is not null and x.dispute_decided_at is null)::bool as dispute_open
from ext_review x
join lateral (select e.id,e.ref,e.title,e.space_id,e.state_id,e.created_at,e.number,e.tenant_id from elements e
	where e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) limit 1) e on true
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.unit_id
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
cross join lateral (select coalesce(x.request_id, x.project_id) as id offset 0) re_key
join lateral (select re.id,re.ref,re.title,re.space_id,re.tenant_id from elements re
	where (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = re_key.id limit 1) re on true
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
cross join lateral (select coalesce(x.impact_id, x.work_package_id) as id offset 0) ie_key
left join lateral (select ie.id,ie.ref,ie.number,ie.space_id,ie.tenant_id from elements ie
	where (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and ie.tenant_id = x.tenant_id and ie.id = ie_key.id limit 1) ie on true
left join spaces is_ on is_.tenant_id = ie.tenant_id and is_.id = ie.space_id
left join ext_impact xi on xi.tenant_id = x.tenant_id and xi.element_id = x.impact_id
left join ext_work_package xw on xw.tenant_id = x.tenant_id and xw.element_id = x.work_package_id
cross join lateral (select coalesce(xi.application_id, xw.application_id) as id offset 0) ap_key
left join lateral (select ap.title from elements ap
	where (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = ap_key.id limit 1) ap on true
where x.element_id = any(sqlc.arg(ids)::uuid[]) order by case when x.stage in ('compile','clarification') then coalesce(x.compile_due_on, x.due_on) else x.due_on end nulls last, x.element_id;
