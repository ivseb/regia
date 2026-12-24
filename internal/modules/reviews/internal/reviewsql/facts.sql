-- Conteggi delle valutazioni attive (non annullate, non sostituite da una nuova) di una richiesta
-- (comprese quelle dei suoi impatti), di un impatto, di un progetto o di un work package.
-- L'id di un elemento compare in una sola delle quattro colonne. Una valutazione conclusa con un
-- disaccordo sull'esito ancora da decidere conta come aperta.

-- name: ReviewCounts :one
select count(*)::int as total,
       (count(*) filter (where r.stage not in ('concluded','cancelled') or (r.dispute_at is not null and r.dispute_decided_at is null)))::int as open,
       (count(*) filter (where r.mandatory and (r.stage not in ('concluded','cancelled') or (r.dispute_at is not null and r.dispute_decided_at is null))))::int as mandatory_open,
       (count(*) filter (where r.stage = 'concluded' and r.outcome_polarity = 'negative'))::int as negative,
       (count(*) filter (where r.stage in ('submitted','exam') and r.due_on < sqlc.arg(today)::date))::int as late,
       coalesce((select count(*) from review_prescriptions p join ext_review r2 on r2.tenant_id = p.tenant_id and r2.element_id = p.review_id
                 where p.status = 'accepted' and r2.stage = 'concluded' and r2.superseded_by is null
                   and (r2.request_id = sqlc.arg(subject)::uuid or r2.impact_id = sqlc.arg(subject)::uuid or r2.project_id = sqlc.arg(subject)::uuid or r2.work_package_id = sqlc.arg(subject)::uuid)), 0)::int as prescriptions,
       coalesce(array_agg(distinct coalesce(t.name, aa.name)) filter (where coalesce(t.name, aa.name) is not null), '{}'::text[])::text[] as teams
from ext_review r
join review_types rt on rt.tenant_id = r.tenant_id and rt.id = r.review_type_id
left join org_units t on t.tenant_id = r.tenant_id and t.id = r.unit_id
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
where r.stage <> 'cancelled' and r.superseded_by is null
  and (r.request_id = sqlc.arg(subject)::uuid or r.impact_id = sqlc.arg(subject)::uuid or r.project_id = sqlc.arg(subject)::uuid or r.work_package_id = sqlc.arg(subject)::uuid);

-- name: ProjectReviewCounts :one
select
  (count(*) filter (where work_package_id is null and mandatory and (stage not in ('concluded','cancelled') or (dispute_at is not null and dispute_decided_at is null))))::int as project_open,
  (count(*) filter (where work_package_id is null and stage = 'concluded' and outcome_polarity = 'negative'))::int as project_negative,
  (count(*) filter (where work_package_id is not null and mandatory and (stage not in ('concluded','cancelled') or (dispute_at is not null and dispute_decided_at is null))))::int as work_package_open,
  (count(*) filter (where work_package_id is not null and stage = 'concluded' and outcome_polarity = 'negative'))::int as work_package_negative
from ext_review where project_id = sqlc.arg(project_id)::uuid and stage <> 'cancelled' and superseded_by is null;

-- name: RevisitCount :one
select count(*)::int from ext_review
where (request_id = sqlc.arg(subject)::uuid or impact_id = sqlc.arg(subject)::uuid or project_id = sqlc.arg(subject)::uuid or work_package_id = sqlc.arg(subject)::uuid)
  and stage = 'concluded' and superseded_by is null and revisit_at is not null;

-- name: WorkPackageApplicationFacts :one
select ap.title, a.criticality, a.supports_critical_function, a.data_classification
from ext_work_package x
join elements ap on ap.tenant_id = x.tenant_id and ap.id = x.application_id and ap.deleted_at is null and (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id))
left join ext_application a on a.tenant_id = x.tenant_id and a.element_id = x.application_id
where x.element_id = $1;

-- name: GateReviewIDs :many
select element_id::text from ext_review
where (request_id = sqlc.arg(subject)::uuid or impact_id = sqlc.arg(subject)::uuid or project_id = sqlc.arg(subject)::uuid or work_package_id = sqlc.arg(subject)::uuid)
  and stage <> 'cancelled' and superseded_by is null
  and ((mandatory and (stage <> 'concluded' or (dispute_at is not null and dispute_decided_at is null)))
       or (sqlc.arg(negative)::bool and stage = 'concluded' and outcome_polarity = 'negative'))
order by (stage = 'concluded'), element_id;

-- name: OwnerActors :many
select m.id::text as id, m.display_name from role_assignments sh
join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id
join members m on m.tenant_id = sh.tenant_id and m.status = 'active'
  and (m.id = sh.member_id or (sh.group_id is not null and m.id in (select gm.member_id from group_effective_members(sh.group_id) gm(member_id))))
where sh.element_id = sqlc.arg(element_id)::uuid and ro.key = any(sqlc.arg(roles)::text[])
group by m.id, m.display_name order by m.display_name;
