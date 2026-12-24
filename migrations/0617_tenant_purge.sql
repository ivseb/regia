-- Eliminare un'organizzazione: la riga di tenants si cancella da sola solo quando dentro non c'è niente, perché diverse
-- chiavi esterne (elementi → tipi, costi → categorie…) vogliono che si tolga prima chi le usa. L'ordine si ricava ogni
-- volta dai vincoli, così vale anche per le tabelle che arriveranno. Parte solo per un'organizzazione «in chiusura»
-- (offboarding): un delete dato per sbaglio su una attiva o sospesa resta fermato dai vincoli.
create function purge_tenant() returns trigger language plpgsql as $$
declare
    pending regclass[];
    ready regclass[];
    done regclass[] := '{}';
    target regclass;
begin
    select array_agg(c.oid::regclass) into pending
    from pg_class c
    join pg_attribute a on a.attrelid = c.oid and a.attname = 'tenant_id' and not a.attisdropped
    where c.relnamespace = 'public'::regnamespace and c.relkind in ('r', 'p') and not c.relispartition;
    while cardinality(pending) > 0 loop
        -- Prima le tabelle che nessun'altra tra le rimaste indica.
        select array_agg(p.t) into ready from unnest(pending) as p(t)
        where not exists (select from pg_constraint k
            where k.contype = 'f' and k.confrelid = p.t and k.conrelid <> p.t and k.conrelid = any (pending));
        if ready is null then
            -- Due tabelle che si indicano a vicenda: si apre il cerchio dal legame che, cancellando, si svuota da sé.
            select array_agg(p.t) into ready from unnest(pending) as p(t)
            where not exists (select from pg_constraint k
                where k.contype = 'f' and k.confdeltype <> 'n' and k.confrelid = p.t and k.conrelid <> p.t and k.conrelid = any (pending));
        end if;
        if ready is null then
            raise exception 'foreign keys form a cycle between %', pending;
        end if;
        -- Togliere una riga può farne riscrivere una in una tabella già svuotata (i totali dei costi, ricalcolati a ogni
        -- movimento tolto): chi indica le tabelle di questo giro si svuota di nuovo subito prima.
        for target in select d.t from unnest(done) with ordinality as d(t, n)
            where exists (select from pg_constraint k where k.contype = 'f' and k.conrelid = d.t and k.confrelid = any (ready)) order by d.n loop
            execute format('delete from %s where tenant_id = $1', target) using old.id;
        end loop;
        foreach target in array ready loop
            execute format('delete from %s where tenant_id = $1', target) using old.id;
        end loop;
        done := done || ready;
        select array_agg(p.t) into pending from unnest(pending) as p(t) where p.t <> all (ready);
    end loop;
    foreach target in array done loop
        execute format('delete from %s where tenant_id = $1', target) using old.id;
    end loop;
    return old;
end $$;
create trigger purge_tenant before delete on tenants for each row when (old.status = 'offboarding') execute function purge_tenant();

-- Il registro di un'organizzazione va via con lei: che è stata eliminata, quando e da chi resta qui, fuori da ogni
-- organizzazione. La legge solo chi amministra l'istanza, quindi mytrack_app non riceve permessi.
create table tenant_deletions (
    former_id uuid primary key,
    slug text not null,
    name text not null,
    members int not null,
    deleted_at timestamptz not null default now(),
    deleted_by uuid references accounts (id) on delete set null
);
create index tenant_deletions_deleted_by_idx on tenant_deletions (deleted_by);

-- Cancellando un ruolo, l'unità che lo dà ai suoi membri perde il ruolo, non l'organizzazione a cui appartiene: senza
-- indicare la colonna si svuotava anche tenant_id e la cancellazione falliva.
alter table org_units drop constraint org_units_member_role_fk;
alter table org_units add constraint org_units_member_role_fk
    foreign key (tenant_id, member_role_id) references roles (tenant_id, id) on delete set null (member_role_id);
