-- Chi conosce il lavoro conferma la stima di una richiesta. Vale per gli importi che ha letto: se cambiano, va riletta. Chi
-- lo può fare lo dice il ruolo (verifies_estimate): di partenza il referente IT.
alter table ext_demand
    add column estimate_verified_by uuid,
    add column estimate_verified_at timestamptz,
    add column estimate_verified_low_cents bigint,
    add column estimate_verified_high_cents bigint,
    add constraint ext_demand_verified_by_fk foreign key (tenant_id, estimate_verified_by) references members(tenant_id, id),
    add constraint ext_demand_verified_check check ((estimate_verified_by is null) = (estimate_verified_at is null));
create index ext_demand_verified_by_idx on ext_demand (tenant_id, estimate_verified_by) where estimate_verified_by is not null;

update roles set capabilities = capabilities || '{"verifies_estimate": true}'::jsonb
where key = 'it_contact' and capabilities <> '{}'::jsonb and not capabilities ? 'verifies_estimate';
