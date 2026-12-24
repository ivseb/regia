-- Chi dà i pareri: ogni organizzazione ha le sue competenze (sicurezza, architettura, privacy…) e dice quale unità le
-- segue. Finché non lo dice il parere resta «da assegnare»: si apre lo stesso, ferma i gate come gli altri e lo vede chi
-- amministra. Prima Regia creava un ufficio per ciascuna competenza, anche dove l'organizzazione non ne aveva.
create table advice_areas (
    tenant_id uuid not null references tenants(id) on delete cascade,
    key text not null check (key ~ '^[a-z][a-z0-9_]{0,62}$'),
    name text not null check (length(name) between 1 and 120),
    -- Vuota: da assegnare.
    unit_id uuid,
    -- Falsa quando l'organizzazione dice che quel parere non le serve: i suoi tipi di valutazione sono archiviati.
    needed boolean not null default true,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    primary key (tenant_id, key),
    foreign key (tenant_id, unit_id) references org_units(tenant_id, id) on delete set null (unit_id)
);
select enable_tenant_rls('advice_areas');
grant select, insert, update, delete on advice_areas to mytrack_app;
create index advice_areas_unit on advice_areas (tenant_id, unit_id) where unit_id is not null;

alter table review_types add column area_key text;
alter table review_types alter column unit_id drop not null;
alter table review_types add constraint review_types_area_fk foreign key (tenant_id, area_key) references advice_areas(tenant_id, key);
alter table review_types add constraint review_types_who_check check (unit_id is not null or area_key is not null);
create index review_types_area on review_types (tenant_id, area_key) where area_key is not null;

alter table ext_review alter column unit_id drop not null;

-- Un requisito verificato da una competenza senza unità resta da assegnare allo stesso modo.
alter table ext_requirement add column verifier_area text;
alter table ext_requirement add constraint ext_requirement_verifier_area_fk
    foreign key (tenant_id, verifier_area) references advice_areas(tenant_id, key);
alter table ext_requirement drop constraint ext_requirement_verifier;
alter table ext_requirement add constraint ext_requirement_verifier
    check (verifier_unit_id is not null or verifier_role is not null or verifier_area is not null);
create index ext_requirement_verifier_area on ext_requirement (tenant_id, verifier_area) where verifier_area is not null;

-- Chi ha già gli uffici di partenza li tiene: diventano l'unità della loro competenza.
insert into advice_areas (tenant_id, key, name, unit_id)
select u.tenant_id, u.code, left(u.name, 120), u.id from org_units u
where u.code in ('security', 'architecture', 'privacy', 'compliance', 'infrastructure') and u.kind <> 'supplier' and not u.archived
  and exists (select from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id)
on conflict do nothing;
update review_types y set area_key = a.key from advice_areas a where a.tenant_id = y.tenant_id and a.unit_id = y.unit_id;
