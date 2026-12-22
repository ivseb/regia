-- name: CriticalityLabels :many
select system_value, label from criticality_labels;

-- name: DeleteCriticalityLabel :exec
delete from criticality_labels where system_value = $1;

-- name: SaveCriticalityLabel :exec
insert into criticality_labels (tenant_id, system_value, label, ordinal) values (app_tenant(), $1, $2, $3)
on conflict (tenant_id, system_value) do update set label = excluded.label, ordinal = excluded.ordinal;
