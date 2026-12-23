-- Dove gira un'applicazione e da dove si raggiunge lo dicono le pipeline a ogni rilascio. Regia tiene l'ultima cosa che
-- hanno detto (declared) accanto a ciò che vale: se le due non coincidono decide una persona, e la sua scelta resta
-- (declared_kept) finché la pipeline non dice qualcosa di nuovo.
alter table installations
    add column declared jsonb check (declared is null or jsonb_typeof(declared) = 'object'),
    add column declared_at timestamptz,
    add column declared_kept boolean not null default false,
    -- Chi ha detto su quale piattaforma gira. Per gli indirizzi è scritto accanto a ognuno, in addresses.
    add column platform_said text not null default '' check (platform_said in ('', 'pipeline'));

-- Le pipeline chiamano una piattaforma con il suo nome tecnico, le persone con il proprio: aliases tiene insieme i due.
alter table platforms
    add column aliases text[] not null default '{}',
    -- Nata da un rilascio: nessuno l'ha ancora descritta.
    add column from_pipeline boolean not null default false;

-- Ciò che nessuna persona ha scritto è arrivato da una pipeline: solo così un rilascio nuovo lo può aggiornare.
update installations i set platform_said = case when i.platform_id is null then '' else 'pipeline' end,
  addresses = (select coalesce(jsonb_agg(a.value || jsonb_strip_nulls(jsonb_build_object(
      'from', case when coalesce(a.value->>'url', '') <> '' then 'pipeline' end,
      'said', case when coalesce(a.value->>'exposure', '') <> '' then 'pipeline' end)) order by a.ordinality), '[]')
    from jsonb_array_elements(i.addresses) with ordinality a)
where not exists (select 1 from audit_log l where l.tenant_id = i.tenant_id and l.entity_id = i.id and l.action = 'devsecops.installation.update');
