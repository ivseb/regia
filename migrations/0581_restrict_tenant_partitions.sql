-- Le politiche della radice proteggono gli accessi attraverso di essa. Le partizioni
-- create dalle installazioni esistenti possono aver ereditato privilegi diretti.
do $partitions$
declare
    child record;
begin
    for child in
        select c.relname
        from pg_catalog.pg_class c
        where c.relnamespace = 'public'::regnamespace and c.relispartition
          and c.relkind in ('r', 'p')
          and exists (select 1 from pg_catalog.pg_attribute a where a.attrelid = c.oid
                      and a.attname = 'tenant_id' and not a.attisdropped)
        order by c.oid
    loop
        execute format('revoke all privileges on table public.%I from mytrack_app', child.relname);
    end loop;
end
$partitions$;
