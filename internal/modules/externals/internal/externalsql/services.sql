-- name: Services :many
select x.id::text as id, x.name, x.provider, x.way, x.purpose, x.people, x.data_level, x.data, x.region,
  coalesce(x.owner_id::text, '')::text as owner_id, coalesce(o.display_name, '')::text as owner,
  x.agreement, x.agreement_ref, x.agreement_until, coalesce(x.provider_element_id::text, '')::text as provider_id,
  x.addresses, x.status, x.status_note, coalesce(sb.display_name, '')::text as status_by, x.status_at, x.recorded_at,
  x.accepted, x.accepted_note, coalesce(ab.display_name, '')::text as accepted_by, x.accepted_at,
  coalesce(x.asked_to::text, '')::text as asked_to_id, coalesce(t.display_name, '')::text as asked_to,
  coalesce(x.asked_by::text, '')::text as asked_by_id, coalesce(b.display_name, '')::text as asked_by, x.asked_at, x.asked_message, x.settled_at,
  x.created_at
from external_services x
left join members o on o.tenant_id = x.tenant_id and o.id = x.owner_id
left join members sb on sb.tenant_id = x.tenant_id and sb.id = x.status_by
left join members ab on ab.tenant_id = x.tenant_id and ab.id = x.accepted_by
left join members t on t.tenant_id = x.tenant_id and t.id = x.asked_to
left join members b on b.tenant_id = x.tenant_id and b.id = x.asked_by
where (sqlc.arg(id)::text = '' or x.id::text = sqlc.arg(id)::text)
order by lower(x.name), x.id;

-- name: Uses :many
-- Chi usa ogni servizio, detto da una persona o trovato da una pipeline, una riga per applicazione. visible dice se chi
-- legge può sapere quale applicazione è.
with used as (
  select u.external_service_id, u.application_id, true as declared, ''::text as environment, null::timestamptz as first_seen_at,
    null::timestamptz as last_seen_at, null::timestamptz as gone_at
  from external_service_uses u
  union all
  -- Tolta un'installazione, sparisce anche ciò che usava.
  select g.external_service_id, s.application_element_id, false, g.environment, g.first_seen_at, g.last_seen_at,
    coalesce(g.gone_at, case when i.retired_at > g.last_seen_at then i.retired_at end)
  from external_service_sightings g
  join services s on s.tenant_id = g.tenant_id and s.id = g.service_id and s.application_element_id is not null
  left join environments n on n.tenant_id = g.tenant_id and n.name = g.environment
  left join installations i on i.tenant_id = n.tenant_id and i.environment_id = n.id and i.service_id = g.service_id
)
select u.external_service_id::text as service_id, e.id::text as id, coalesce(e.ref, '')::text as ref, e.title,
  (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))::boolean as visible,
  coalesce(a.criticality, '')::text as criticality, coalesce(a.owner_team_id::text, '')::text as team_id,
  coalesce(m.id::text, '')::text as lead_id, coalesce(m.display_name, '')::text as lead,
  bool_or(u.declared)::boolean as declared,
  coalesce(array_agg(distinct u.environment) filter (where not u.declared and u.gone_at is null), '{}')::text[] as environments,
  min(u.first_seen_at)::timestamptz as first_seen_at, max(u.last_seen_at)::timestamptz as last_seen_at,
  (max(u.gone_at) filter (where not u.declared))::timestamptz as gone_at,
  (count(*) filter (where not u.declared and u.gone_at is null))::int as found
from used u
join elements e on e.id = u.application_id and e.deleted_at is null
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join org_units o on o.tenant_id = a.tenant_id and o.id = a.owner_team_id
left join members m on m.tenant_id = o.tenant_id and m.id = o.manager_id
where (sqlc.arg(id)::text = '' or u.external_service_id::text = sqlc.arg(id)::text)
group by u.external_service_id, e.tenant_id, e.id, a.tenant_id, a.element_id, m.tenant_id, m.id
order by lower(e.title), e.id;

-- name: LooseSightings :many
-- Parti trovate con un servizio esterno ma non ancora collegate a un'applicazione.
select g.external_service_id::text as service_id, s.name, max(g.last_seen_at)::timestamptz as last_seen_at
from external_service_sightings g
join services s on s.tenant_id = g.tenant_id and s.id = g.service_id and s.application_element_id is null
where g.gone_at is null and (sqlc.arg(id)::text = '' or g.external_service_id::text = sqlc.arg(id)::text)
group by g.external_service_id, s.name order by s.name;

-- name: Areas :many
-- L'area di ogni team: la prima unità sopra che non sia un team, un fornitore o un programma.
with recursive up as (
  select t.id as team_id, t.id, t.parent_id, t.name, t.kind, 0 as depth from org_units t
  union all
  select u.team_id, p.id, p.parent_id, p.name, p.kind, u.depth + 1 from up u join org_units p on p.id = u.parent_id where u.depth < 20
)
select distinct on (team_id) team_id::text as team_id, id::text as id, name from up
order by team_id, (kind in ('team', 'supplier', 'program')), depth;

-- name: Contracts :many
-- I contratti del registro dei fornitori: quando finisce l'ultimo, per ogni fornitore collegato.
select x.provider_element_id::text as provider_id, coalesce(e.ref, '')::text as ref, e.title,
  count(c.id)::int as contracts, coalesce(bool_or(c.id is not null and (c.end_date is null or c.auto_renewal)), false)::boolean as open_ended,
  coalesce(to_char(max(c.end_date), 'YYYY-MM-DD'), '')::text as ends
from (select distinct tenant_id, provider_element_id from external_services where provider_element_id is not null) x
join elements e on e.tenant_id = x.tenant_id and e.id = x.provider_element_id and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join ict_contracts c on c.tenant_id = x.tenant_id and c.provider_element_id = x.provider_element_id
group by x.provider_element_id, e.ref, e.title;

-- name: IsProvider :one
select exists (select 1 from ext_ict_provider p join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id and e.deleted_at is null
  where p.element_id = sqlc.arg(id)::uuid and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))::boolean;

-- name: Application :one
select e.id::text as id, e.title, coalesce(o.manager_id::text, '')::text as lead_id
from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join org_units o on o.tenant_id = a.tenant_id and o.id = a.owner_team_id
where (e.ref = sqlc.arg(ref)::text or e.id::text = sqlc.arg(ref)::text) and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: LeadsTeam :one
select exists (select 1 from org_units where manager_id = sqlc.arg(member)::uuid)::boolean;
