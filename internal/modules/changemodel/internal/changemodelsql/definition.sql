-- name: ReadDefinition :one
select condition, window_spec, case when valid_until is null then null else to_char(valid_until, 'YYYY-MM-DD') end as valid_until, sample_rate, revoke_proposed_at, revoke_reason,
    revoke_incident_id, revoke_proposed_by
from ext_change_model where element_id::text = sqlc.arg(element_id)::text;

-- name: PreviewElementIDs :many
select e.id::text from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where t.key = $1 and e.deleted_at is null and not e.is_draft and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
order by e.number desc limit sqlc.arg(max_rows)::int;

-- name: SetCondition :exec
update ext_change_model set condition = $2 where element_id::text = sqlc.arg(element_id)::text;

-- name: ClearWindow :exec
update ext_change_model set window_spec = null where element_id::text = sqlc.arg(element_id)::text;

-- name: SetWindow :exec
update ext_change_model set window_spec = sqlc.arg(window_spec)::jsonb where element_id::text = sqlc.arg(element_id)::text;

-- name: SetValidUntil :exec
update ext_change_model set valid_until = nullif(sqlc.arg(valid_until)::text, '')::date where element_id::text = sqlc.arg(element_id)::text;

-- name: SetSampleRate :exec
update ext_change_model set sample_rate = $2 where element_id::text = sqlc.arg(element_id)::text;

-- name: InsertModel :exec
insert into ext_change_model (tenant_id, element_id) values (app_tenant(), $1);

-- name: ClearRevokeProposal :exec
update ext_change_model set revoke_proposed_at = null, revoke_reason = null, revoke_incident_id = null, revoke_proposed_by = null
where element_id::text = sqlc.arg(element_id)::text;

-- name: ProposeRevoke :execrows
update ext_change_model set revoke_proposed_at = now(), revoke_reason = $2, revoke_incident_id = sqlc.narg(incident_id), revoke_proposed_by = sqlc.narg(proposed_by)
where element_id::text = sqlc.arg(element_id)::text and revoke_proposed_at is null;
