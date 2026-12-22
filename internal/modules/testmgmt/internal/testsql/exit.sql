-- name: OrgExitDefault :one
select exit_defaults -> sqlc.arg(kind)::text as criteria from testing_settings;

-- name: CycleExitSettings :one
select cycle_kind, exit_criteria from test_sets where id::text = $1;

-- name: ExitCycleItems :many
select (coalesce(c.ref, i.test_key) || case when i.variant='' then '' else ' · '||i.variant end)::text as key, i.status from test_set_items i
		left join elements c on c.tenant_id = i.tenant_id and c.id = i.test_case_id
		where i.test_set_id::text = $1 order by i.position, i.test_key;

-- name: ExitOpenDefectKeys :many
select coalesce(e.ref, d.external_id)::text from test_defects d
				left join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id
				where d.open and d.severity = sqlc.arg(severity)::text and sqlc.arg(cycle_id)::uuid = any(d.test_set_ids) order by d.first_seen_at;

-- name: ExitRequirementProof :many
select coalesce(t.ref, '')::text as ref, coalesce(bool_or(i.status in ('passed', 'failed')), false)::bool as proved
			from test_set_items i
			join relations r on r.tenant_id = i.tenant_id and r.source_id = i.test_case_id
			join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation)::text
			join elements t on t.tenant_id = r.tenant_id and t.id = r.target_id and t.deleted_at is null
			where i.test_set_id::text = sqlc.arg(cycle_id)::text and i.status <> 'na'
			group by t.id, t.ref, t.number order by t.number;
