-- Gli avvisi del browser. L'invio passa dai servizi di chi fa il browser, quindi parte solo se l'organizzazione lo accende.
create table tenant_push (
    tenant_id uuid primary key default app_tenant() references tenants(id) on delete cascade,
    enabled boolean not null default false,
    updated_by uuid,
    updated_at timestamptz not null default now(),
    foreign key (tenant_id, updated_by) references members(tenant_id, id)
);
create index tenant_push_updated_by on tenant_push (tenant_id, updated_by) where updated_by is not null;
select enable_tenant_rls('tenant_push');
grant select, insert, update, delete on tenant_push to mytrack_app;

-- I dispositivi su cui una persona ha chiesto gli avvisi. L'indirizzo è del browser, non della persona: se sullo stesso
-- browser entra qualcun altro, la riga passa a chi è entrato.
create table push_devices (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    member_id uuid not null,
    endpoint text not null check (length(endpoint) between 1 and 2000),
    p256dh bytea not null check (length(p256dh) = 65),
    auth bytea not null check (length(auth) = 16),
    label text not null default '' check (length(label) <= 80),
    created_at timestamptz not null default now(),
    last_sent_at timestamptz,
    last_error text,
    primary key (tenant_id, id),
    unique (tenant_id, endpoint),
    foreign key (tenant_id, member_id) references members(tenant_id, id) on delete cascade
);
create index push_devices_member on push_devices (tenant_id, member_id);
select enable_tenant_rls('push_devices');
grant select, insert, update, delete on push_devices to mytrack_app;

-- Solo le scelte diverse da quella di partenza, così un tipo nuovo nasce acceso o spento secondo il suo gruppo.
alter table notification_prefs
    add column push_on_kinds text[] not null default '{}',
    add column push_off_kinds text[] not null default '{}';

-- Le notifiche nascono da molte query e da qualche funzione: la coda si riempie qui, una volta per tutte. Se la persona
-- le vuole davvero lo decide chi invia, che conosce i gruppi.
create function enqueue_push() returns trigger language plpgsql as $$
begin
    insert into outbox_events (tenant_id, kind, payload)
    select new.tenant_id, 'notification.push', jsonb_build_object('notification_id', new.id)
    where exists (select from tenant_push t where t.tenant_id = new.tenant_id and t.enabled)
      and exists (select from push_devices d where d.tenant_id = new.tenant_id and d.member_id = new.member_id);
    return null;
end $$;
create trigger enqueue_push after insert on notifications for each row execute function enqueue_push();
