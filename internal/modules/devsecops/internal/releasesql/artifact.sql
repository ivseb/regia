-- name: ActiveServiceID :one
select id::text from services where id::text = sqlc.arg(service)::text and archived_at is null;

-- name: ReleaseFingerprints :many
select distinct coalesce(digest, '')::text as digest, coalesce(commit, '')::text as commit from releases where service_id = sqlc.arg(service_id)::uuid and version = sqlc.arg(version)::text and withdrawn_at is null;

-- name: ArtifactProofs :many
with all_proofs as (
	select p.id::text as id, p.kind, p.source, p.reference, p.outcome, p.digest, p.commit_ref, p.phase, p.rule_version, p.spec_hash, p.details, p.observed_at, p.recorded_at, coalesce(m.display_name, '')::text as author
	from artifact_proofs p left join members m on m.tenant_id = p.tenant_id and m.id = p.author_id where p.service_id = sqlc.arg(service_id)::uuid and p.version = sqlc.arg(version)::text
	union all select id::text, 'security', scanner, id::text, 'received', digest, coalesce(commit, ''), '', '', '', '{}'::text[], scanned_at, received_at, '' from vuln_reports where service_id = sqlc.arg(service_id)::uuid and version = sqlc.arg(version)::text
	union all select id::text, 'sbom', format, document_sha256, 'received', digest, '', '', '', '', '{}'::text[], received_at, received_at, '' from sboms where service_id = sqlc.arg(service_id)::uuid and version = sqlc.arg(version)::text
	union all select d.id::text, 'deployment', e.name, d.id::text, case d.status when 'succeeded' then 'passed' when 'failed' then 'failed' else 'warning' end, coalesce(d.digest, ''), '', '', '', '', '{}'::text[], d.started_at, d.started_at, ''
	from deployments_live d join environments e on d.tenant_id = e.tenant_id and d.environment_id = e.id where d.service_id = sqlc.arg(service_id)::uuid and d.version = sqlc.arg(version)::text and not e.ignored and not e.temporary)
select * from all_proofs order by observed_at desc, recorded_at desc, id desc limit 501;

-- name: ArtifactExceptions :many
select x.proof_id::text as proof_id, x.id::text as id, x.reason, coalesce(m.display_name, '')::text as owner, coalesce(a.display_name, '')::text as decided_by, x.decided_at, x.valid_until, coalesce(m.status = 'active', false)::boolean as active
from artifact_api_exceptions x left join members m on x.tenant_id = m.tenant_id and x.owner_id = m.id
left join members a on x.tenant_id = a.tenant_id and x.decided_by = a.id where x.proof_id = any(sqlc.arg(proof_ids)::uuid[]) order by x.decided_at desc;

-- name: InsertArtifactProof :one
insert into artifact_proofs (tenant_id, service_id, version, digest, commit_ref, kind, source, reference, outcome, phase, rule_version, spec_hash, details, author_id, observed_at)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) returning id::text;

-- name: ApiProofKey :one
select service_id::text as service, version, digest, commit_ref from artifact_proofs where id::text = sqlc.arg(proof)::text and kind = 'api';

-- name: InsertApiException :execrows
insert into artifact_api_exceptions (tenant_id, id, proof_id, reason, owner_id, valid_until, decided_by, decided_at)
select app_tenant(), sqlc.arg(id)::uuid, p.id, sqlc.arg(reason)::text, m.id, sqlc.arg(valid_until)::pg_catalog.timestamptz, sqlc.narg(decided_by)::uuid, sqlc.arg(now)::pg_catalog.timestamptz
from artifact_proofs p join members m on m.tenant_id = p.tenant_id and m.id::text = sqlc.arg(owner)::text and m.status = 'active'
where p.id::text = sqlc.arg(proof)::text and p.kind = 'api' and p.outcome = 'failed'
and not exists (select 1 from artifact_api_exceptions x join members u on u.tenant_id = x.tenant_id and u.id = x.owner_id and u.status = 'active' where x.proof_id = p.id and x.valid_until > sqlc.arg(now)::pg_catalog.timestamptz)
and not exists (select 1 from artifact_proofs y where y.service_id = p.service_id and y.version = p.version and y.digest = p.digest and y.commit_ref = p.commit_ref and y.kind = 'api' and (y.observed_at, y.recorded_at, y.id) > (p.observed_at, p.recorded_at, p.id) and (y.phase = p.phase or y.spec_hash <> p.spec_hash or y.rule_version <> p.rule_version));

-- name: ServiceExposures :many
with installed as (
	select distinct on (d.environment_id) d.service_id, e.name, e.ordinal, d.version, coalesce(d.digest, '') as digest
	from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
	where d.service_id::text = sqlc.arg(service)::text and d.status = 'succeeded' and not e.ignored and not e.temporary
	order by d.environment_id, d.started_at desc, d.id desc)
select i.name, i.version, i.digest::text as digest, count(distinct v.id) as reports,
	count(distinct v.id) filter (where v.scanned_at between sqlc.arg(fresh_from)::pg_catalog.timestamptz and sqlc.arg(fresh_to)::pg_catalog.timestamptz) as fresh,
	coalesce((array_agg(distinct f.cve order by f.cve) filter (where f.cve is not null))[1:25], '{}')::text[] as cves, count(distinct f.cve) as total
from installed i left join lateral (
	select distinct on (v.scanner) v.id, v.scanned_at from vuln_reports v
	where v.service_id = i.service_id and v.version = i.version and coalesce(v.digest, '') = i.digest
	order by v.scanner, v.scanned_at desc, v.received_at desc, v.id desc
) v on true
left join vuln_report_findings l on l.report_id = v.id
left join findings f on f.id = l.finding_id and f.category = 'vulnerability' and f.stage in ('open', 'taken', 'in_progress', 'exception')
group by i.name, i.ordinal, i.version, i.digest order by i.ordinal, i.name;
