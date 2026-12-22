-- name: RequestImpactApplications :many
select distinct application_id::text as application_id from ext_impact where request_id = $1;
