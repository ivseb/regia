-- name: ReachInstallations :many
-- Da dove si raggiunge ogni applicazione. Contano tutti gli ambienti: un collaudo aperto a Internet è una porta come
-- le altre. protections sono quelle che ci stanno davanti e valgono oggi, idle quelle che ci sono ma non valgono.
select s.application_element_id::text as application_id, i.exposure, e.name as environment, e.is_production,
  coalesce(p.name, '')::text as platform, coalesce(p.kind, '')::text as platform_kind,
  coalesce((select array_agg(distinct pr.name) from protection_targets t join protections pr on pr.tenant_id = t.tenant_id and pr.id = t.protection_id
    where t.tenant_id = i.tenant_id and (t.installation_id = i.id or t.platform_id = i.platform_id) and pr.archived_at is null
      and protection_works(pr.mode, pr.archived_at, pr.verified_at, pr.verify_days)), '{}')::text[] as protections,
  coalesce((select array_agg(distinct pr.name) from protection_targets t join protections pr on pr.tenant_id = t.tenant_id and pr.id = t.protection_id
    where t.tenant_id = i.tenant_id and (t.installation_id = i.id or t.platform_id = i.platform_id) and pr.archived_at is null
      and not protection_works(pr.mode, pr.archived_at, pr.verified_at, pr.verify_days)), '{}')::text[] as idle
from installations i
join services s on s.tenant_id = i.tenant_id and s.id = i.service_id and s.archived_at is null
join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id and not e.ignored and not e.temporary
left join platforms p on p.tenant_id = i.tenant_id and p.id = i.platform_id
where i.retired_at is null and s.application_element_id = any(sqlc.arg(ids)::uuid[])
order by 1, e.is_production desc, e.name, i.id;

-- name: ReachProblems :many
-- I problemi gravi (critici, già usati in attacchi, o segreti che funzionano ancora) aperti, uno per applicazione. shielded: tutte le
-- installazioni su Internet del servizio stanno dietro una protezione che ferma proprio quel problema.
with shields as materialized (select installation_id, cve from shielded_installations())
select f.application_element_id::text as application_id, coalesce(nullif(f.cve, ''), f.rule_ref, f.id::text)::text as cve,
  bool_or(f.kev)::boolean as kev, coalesce(max(f.package) filter (where f.category = 'vulnerability'), '')::text as package, coalesce(max(f.summary), max(f.package), '')::text as summary,
  coalesce(bool_or(f.validity = 'valid'), false)::boolean as live_secret,
  coalesce(max(f.fixed_in), '')::text as fixed_in, min(f.due_at)::timestamptz as due_at,
  -- Il servizio che ha il problema è lui stesso aperto a Internet, o non si sa di quale servizio si parla.
  bool_or(f.service_id is null or exists (select 1 from installations i where i.tenant_id = f.tenant_id and i.service_id = f.service_id
    and i.exposure = 'internet' and i.retired_at is null))::boolean as open,
  (not bool_or(f.kev) and bool_and(
    exists (select 1 from installations i where i.tenant_id = f.tenant_id and i.service_id = f.service_id and i.exposure = 'internet' and i.retired_at is null)
    and not exists (select 1 from installations i where i.tenant_id = f.tenant_id and i.service_id = f.service_id and i.exposure = 'internet' and i.retired_at is null
      and not exists (select 1 from shields x where x.installation_id = i.id and (x.cve = f.cve or x.cve = any(f.aliases))))))::boolean as shielded
from findings f
where f.stage in ('open', 'taken', 'in_progress') and (f.validity = 'valid' or (f.kev or f.severity = 'critical') and f.category in ('vulnerability', 'code', 'config'))
  and f.application_element_id = any(sqlc.arg(ids)::uuid[])
group by f.application_element_id, coalesce(nullif(f.cve, ''), f.rule_ref, f.id::text)
order by 1, bool_or(f.kev) desc, min(f.due_at) nulls last, 2;

-- name: ReachEdges :many
-- Chi chiama chi: dall'applicazione che dipende a quella da cui dipende.
select distinct r.source_id::text as source_id, r.target_id::text as target_id
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.ea_category = 'dependency'
where r.source_id <> r.target_id and r.source_id = any(sqlc.arg(ids)::uuid[]) and r.target_id = any(sqlc.arg(ids)::uuid[])
order by 1, 2;

-- name: LostShields :many
-- Rischi accettati quando una protezione fermava il problema, e adesso nessuna lo ferma più.
select distinct on (x.id) x.id::text as id, p.name as protection
from vuln_exceptions x
join vuln_exception_findings l on l.tenant_id = x.tenant_id and l.exception_id = x.id
join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id
join protection_blocks b on b.tenant_id = f.tenant_id and (b.cve = f.cve or b.cve = any(f.aliases))
join protections p on p.tenant_id = b.tenant_id and p.id = b.protection_id and not protection_works(p.mode, p.archived_at, p.verified_at, p.verify_days)
join protection_targets t on t.tenant_id = p.tenant_id and t.protection_id = p.id
join installations i on i.tenant_id = t.tenant_id and i.service_id = f.service_id and i.retired_at is null and (i.id = t.installation_id or i.platform_id = t.platform_id)
where x.status = 'approved' and x.application_id = any(sqlc.arg(ids)::uuid[])
  and not exists (select 1 from shielded_installations() s where s.installation_id = i.id and (s.cve = f.cve or s.cve = any(f.aliases)))
order by x.id, p.name;
