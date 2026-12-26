-- Il quadro di una Discovery: una pagina sola, ricavata mettendo insieme tutto il materiale comune. Una riga per
-- Discovery: ogni aggiornamento la riscrive. sources sono le versioni lette («id:versione»); built è quando è stata
-- scritta l'ultima volta. lease vale come per le letture: se il servizio si ferma a metà, un altro giro riprende.
create table discovery_pictures (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    state text not null default 'asked' check (state in ('asked', 'running', 'done', 'failed')),
    member_id uuid not null,
    error text not null default '' check (length(error) <= 80),
    tries integer not null default 0,
    lease timestamptz,
    asked timestamptz not null default now(),
    built timestamptz,
    sources text[] not null default '{}',
    content jsonb not null default '{}' check (jsonb_typeof(content) = 'object'),
    rev integer not null default 0,
    primary key (tenant_id, discovery_id),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, member_id) references members(tenant_id, id)
);
create index discovery_pictures_member on discovery_pictures (tenant_id, member_id);
create index discovery_pictures_due on discovery_pictures (asked) where state in ('asked', 'running');

-- Che cosa ha deciso una persona su una voce del quadro. Resta anche quando il quadro si riscrive: per questo la
-- voce è copiata qui com'era. kept: ha senso; fixed: corretta a mano; asked: domanda fatta a qualcuno, si aspetta la
-- risposta; done: decisa o portata nel documento; dropped: scartata.
create table discovery_picture_marks (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    item_id uuid not null,
    mark text not null check (mark in ('kept', 'fixed', 'asked', 'done', 'dropped')),
    item jsonb not null check (jsonb_typeof(item) = 'object'),
    member_id uuid not null default app_member(),
    at timestamptz not null default now(),
    primary key (tenant_id, discovery_id, item_id),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, member_id) references members(tenant_id, id)
);
create index discovery_picture_marks_member on discovery_picture_marks (tenant_id, member_id);

alter table discovery_uses drop constraint discovery_uses_kind_check;
alter table discovery_uses add constraint discovery_uses_kind_check check (kind in ('read', 'tidy', 'prepare', 'ask', 'code', 'picture'));

select enable_tenant_rls('discovery_pictures');
select enable_tenant_rls('discovery_picture_marks');
create policy discovery_picture_read on discovery_pictures as restrictive for select using (discovery_visible(discovery_id));
create policy discovery_picture_mark_read on discovery_picture_marks as restrictive for select using (discovery_visible(discovery_id));
grant select, insert, update, delete on discovery_pictures, discovery_picture_marks to mytrack_app;
