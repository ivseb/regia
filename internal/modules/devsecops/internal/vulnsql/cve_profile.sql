-- name: CVEProfileFeatures :one
select features from cve_profiles
where group_id is null or group_id in (select member_groups(sqlc.arg(member_id)));

-- name: CVEProfileSummary :one
select coalesce((select case when group_id is null then 'all' else 'group' end from cve_profiles), 'off')::text as scope,
  coalesce((select group_id::text from cve_profiles), '')::text as group_id,
  coalesce((select features from cve_profiles), array['inventory']::text[])::text[] as features,
  (select count(*) from vuln_campaigns where status = 'open') as open_campaigns,
  (select count(*) from vuln_campaigns where status = 'open' and owner_id is null) as unowned_campaigns,
  (select count(*) from services) as services;

-- name: OpenCVEGaps :many
select id::text as id, started_at as started, resumed_at as resumed from cve_interruptions where checked_at is null order by started_at desc;

-- name: ClearCVEProfile :exec
delete from cve_profiles where tenant_id = app_tenant();

-- name: SetCVEProfile :execrows
insert into cve_profiles (tenant_id, group_id, features)
select app_tenant(), g.id, sqlc.arg(features)::text[] from (values (sqlc.arg(group_id)::text)) as target(gid)
left join groups g on g.id::text = target.gid and g.system_kind is null where target.gid = '' or g.id is not null
on conflict (tenant_id) do update set group_id = excluded.group_id, features = excluded.features;
