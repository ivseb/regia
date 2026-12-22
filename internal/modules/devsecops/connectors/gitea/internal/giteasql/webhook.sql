-- name: IntegrationTenant :one
select case when true then connector_integration_tenant(sqlc.arg(id)::uuid, 'gitea')::text end;

-- name: InsertDelivery :execrows
insert into inbound_deliveries (tenant_id, integration_id, delivery_id) values (app_tenant(), sqlc.arg(integration_id), sqlc.arg(delivery_id))
on conflict do nothing;

-- name: PruneDeliveries :exec
delete from inbound_deliveries where integration_id = $1 and received_at < now() - interval '30 days';

-- name: IntegrationIsActive :one
select active from integrations where id = $1;

-- name: ConfirmedRepoByExternalID :one
select id from connector_repositories where integration_id = sqlc.arg(integration_id) and external_id = sqlc.arg(external_id) and mapping_status = 'confirmed';
