-- name: Applications :many
-- Le applicazioni in uso che chi legge può vedere, con chi ne risponde. everyone vale per i giri notturni, che non
-- hanno una persona davanti: chi riceve l'avviso è comunque chi risponde dell'applicazione.
select e.id::text as id, coalesce(e.ref, '')::text as ref, e.title, coalesce(a.criticality, '')::text as criticality, a.origin,
  coalesce(t.id::text, '')::text as team_id, coalesce(t.name, '')::text as team, coalesce(m.id::text, '')::text as lead_id, coalesce(m.display_name, '')::text as lead,
  (select max(k.expires_at) from pipeline_keys k where k.tenant_id = e.tenant_id and k.application_id = e.id and k.revoked_at is null)::timestamptz as key_until
from ext_application a
join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null
  and (sqlc.arg(everyone)::boolean or e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
left join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id
where coalesce(a.lifecycle, '') <> 'retired' and a.joined_into is null
  and (sqlc.arg(application)::text = '' or e.ref = sqlc.arg(application)::text or e.id::text = sqlc.arg(application)::text)
order by lower(e.title), e.id;

-- name: Arrivals :many
-- Che cosa è arrivato da ogni servizio e con che ritmo: gap è la distanza, in giorni, che copre nove intervalli su dieci
-- fra un giorno con invii e il successivo, nell'ultimo anno. Conta il giorno in cui il dato è arrivato, non quello che
-- il dato dichiara.
with apps as (select unnest(sqlc.arg(applications)::uuid[]) as id),
svc as (
  select s.* from services s join apps on apps.id = s.application_element_id where s.archived_at is null
),
days as (
  select r.service_id, 'scan' as kind, r.received_at::date as d from vuln_reports r join svc on svc.id = r.service_id where not r.imported and r.received_at > sqlc.arg(since)::timestamptz
  union
  select x.service_id, 'deploy', x.received_at::date from deployments x join svc on svc.id = x.service_id where x.received_at > sqlc.arg(since)::timestamptz
),
steps as (
  select service_id, kind, d - lag(d) over (partition by service_id, kind order by d) as gap from days
  union all
  select service_id, 'any', d - lag(d) over (partition by service_id order by d) from (select distinct service_id, d from days) x
),
rhythm as (
  select service_id, kind, count(*)::int as days, coalesce(percentile_disc(0.9) within group (order by gap), 0)::int as gap from steps group by service_id, kind
)
select s.id::text as id, s.name, coalesce(s.provider, '')::text as provider, coalesce(s.repository, '')::text as repository, s.application_element_id::text as application_id,
  s.last_seen_at, s.silence_told,
  (select max(r.received_at) from vuln_reports r where r.tenant_id = s.tenant_id and r.service_id = s.id and not r.imported)::timestamptz as scan_at,
  (select max(d.received_at) from deployments d where d.tenant_id = s.tenant_id and d.service_id = s.id)::timestamptz as deploy_at,
  coalesce(a.days, 0)::int as any_days, coalesce(a.gap, 0)::int as any_gap, coalesce(c.days, 0)::int as scan_days, coalesce(c.gap, 0)::int as scan_gap,
  exists (select 1 from installations i join environments v on v.tenant_id = i.tenant_id and v.id = i.environment_id
    where i.tenant_id = s.tenant_id and i.service_id = s.id and i.retired_at is null and v.is_production) as installed,
  not exists (select 1 from installations i join environments v on v.tenant_id = i.tenant_id and v.id = i.environment_id
    where i.tenant_id = s.tenant_id and i.service_id = s.id and i.retired_at is null and v.is_production and (i.exposure = '' or i.platform_id is null)) as located
from svc s
left join rhythm a on a.service_id = s.id and a.kind = 'any'
left join rhythm c on c.service_id = s.id and c.kind = 'scan'
order by lower(s.name);

-- name: Unmapped :one
-- I servizi che mandano dati e non sono di nessuna applicazione, e l'ultimo arrivato.
select count(*)::int as services, max(last_seen_at)::timestamptz as last_at from services where application_element_id is null and archived_at is null and last_seen_at is not null;

-- name: TellSilence :exec
update services set silence_told = last_seen_at where id::text = any(sqlc.arg(ids)::text[]);

-- name: TeamPeople :many
-- Chi avvisare quando il team non ha un referente.
select um.member_id::text as id from unit_members um join members m on m.tenant_id = um.tenant_id and m.id = um.member_id and m.status = 'active'
where um.unit_id::text = sqlc.arg(team)::text and (um.valid_to is null or um.valid_to >= current_date);
