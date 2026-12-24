-- name: GroupOpenVulns :many
-- Le vulnerabilità da correggere per gruppo, più la riga del totale (is_total). Contano quelle che la persona vede,
-- con le regole di VulnFilter.Where e di VulnKey: una CVE in più pacchetti dello stesso servizio vale una volta. Ciò che
-- è stato scoperto prima di first_month (AAAA-MM) si somma nel gruppo earlier. Per tipo contano anche segreti, codice,
-- configurazioni e licenze: negli altri raggruppamenti si parla di librerie e immagini.
with v as (
  select f.first_seen,
    (case when f.cve <> '' and f.category = 'vulnerability' then hashtextextended(coalesce(f.service_id, f.application_element_id)::text || '|' || f.cve, 0)
      else hashtextextended(f.id::text, 0) end) as vuln,
    (case sqlc.arg(group_by)::text
      when 'application' then coalesce(f.application_element_id::text, '')
      when 'team' then coalesce(f.team_id::text, '')
      when 'severity' then f.severity::text
      when 'type' then case when f.source like 'manual:%' then 'manual' when f.category <> 'vulnerability' then f.category
        when f.layer = 'image' then 'image' else 'library' end
      when 'month' then case when to_char(f.first_seen at time zone sqlc.arg(zone)::text, 'YYYY-MM') < sqlc.arg(first_month)::text
        then sqlc.arg(earlier)::text else to_char(f.first_seen at time zone sqlc.arg(zone)::text, 'YYYY-MM') end
      else '' end)::text as id,
    (case sqlc.arg(group_by)::text when 'application' then coalesce(ae.title, '') when 'team' then coalesce(t.name, '') else '' end)::text as name
  from findings f
  left join elements ae on ae.tenant_id = f.tenant_id and ae.id = f.application_element_id
  left join org_units t on t.tenant_id = f.tenant_id and t.id = f.team_id
  left join services sv on sv.tenant_id = f.tenant_id and sv.id = f.service_id
  where f.severity <> 'info' and (f.category = 'vulnerability' or sqlc.arg(group_by)::text = 'type') and f.stage in ('open', 'taken', 'in_progress')
    and (sv.id is null or sv.archived_at is null)
    and not exists (select 1 from elements hx where hx.tenant_id = f.tenant_id and hx.id in (f.application_element_id, sv.application_element_id)
      and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
    and (sqlc.narg(application)::uuid is null or f.application_element_id = sqlc.narg(application)::uuid)
    and (not sqlc.arg(followed)::boolean or f.assignee_id = sqlc.narg(member_id)::uuid
      or exists (select 1 from org_units lt where lt.tenant_id = f.tenant_id and lt.id = f.team_id and lt.manager_id = sqlc.narg(member_id)::uuid))
)
select coalesce(v.id, '')::text as id, coalesce(v.name, '')::text as name, (grouping(v.id) = 1)::boolean as is_total,
  count(distinct v.vuln)::int as open,
  coalesce(round(avg(extract(epoch from (sqlc.arg(now)::timestamptz - v.first_seen)) / 86400)), 0)::int as age_days
from v group by grouping sets ((v.id, v.name), ())
order by is_total desc, open desc, name;

-- name: OpenByApplication :many
-- Le vulnerabilità ancora da correggere di ogni applicazione dell'elenco, per gravità. Le condizioni sono quelle del
-- cruscotto senza filtri: stadi aperti, servizi non archiviati, applicazioni riservate solo a chi le vede.
select f.application_element_id::text as application_id, f.severity, count(*)::int as open
from findings f
left join services sv on sv.tenant_id = f.tenant_id and sv.id = f.service_id
where f.application_element_id = any(sqlc.arg(apps)::uuid[]) and f.severity = any(sqlc.arg(severities)::text[])
  and f.category = 'vulnerability' and f.stage in ('open', 'taken', 'in_progress') and (sv.id is null or sv.archived_at is null)
  and not exists (select 1 from elements hx where hx.tenant_id = f.tenant_id and hx.id in (f.application_element_id, sv.application_element_id)
    and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
group by 1, 2;
