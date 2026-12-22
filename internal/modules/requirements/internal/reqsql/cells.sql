-- name: LockCell :exec
select 1 from applicability where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid for update;

-- name: MarkCellReady :exec
update applicability set progress = 'to_verify', implemented_by = sqlc.narg(implemented_by), implemented_at = now(), implementation_note = sqlc.arg(note)::text, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;

-- name: MarkOpenCellReady :execrows
update applicability set progress = 'to_verify', implemented_by = sqlc.narg(implemented_by), implemented_at = now(), implementation_note = sqlc.arg(note)::text, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid and progress = 'open';

-- name: MarkCellVerified :exec
update applicability set progress = 'verified', verified_by = sqlc.narg(verified_by), verified_at = sqlc.arg(verified_at)::pg_catalog.timestamptz, last_verification_id = sqlc.arg(verification_id)::uuid, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;

-- name: MarkCellVerifiedAutomatically :exec
update applicability set progress = 'verified', verified_by = null, verified_at = sqlc.arg(verified_at)::pg_catalog.timestamptz, last_verification_id = sqlc.arg(verification_id)::uuid, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;

-- name: MarkCellRejected :exec
update applicability set progress = 'open', last_verification_id = sqlc.arg(verification_id)::uuid, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;

-- name: ImplementCellFromTest :exec
update applicability set implemented_at = coalesce(implemented_at, sqlc.arg(at)::pg_catalog.timestamptz),
	implementation_note = case when implementation_note = '' then sqlc.arg(note)::text else implementation_note end
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;
