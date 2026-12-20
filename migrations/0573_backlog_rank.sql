-- Ordinare il backlog è un permesso a sé (backlog.rank), distinto da pianificare (element.write).
--
-- Per chi c'è già non cambia nulla: ogni ruolo che modifica gli elementi (di sistema o creato
-- dall'organizzazione) riceve anche l'ordinamento, così come i token API che hanno element.write.
-- Il compito d'unità «Ordinamento del backlog» (unit_rank) nasce in ogni organizzazione, e il
-- «Coordinamento» (unit_coordinate) parte con l'ordinamento: l'organizzazione può toglierlo dal ruolo.

update roles
   set permissions = permissions || array['backlog.rank']
 where permissions @> array['element.write']
   and not permissions @> array['*']
   and not permissions @> array['backlog.rank'];

update roles
   set permissions = array['backlog.rank']
 where key = 'unit_coordinate' and permissions = '{}';

update api_tokens
   set scopes = scopes || array['backlog.rank']
 where scopes @> array['element.write'] and not scopes @> array['backlog.rank'];

do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    insert into roles (tenant_id, key, name, permissions, scopes, delegable)
    values (t, 'unit_rank',
            case when exists (select from tenant_language where tenant_id = t and locale = 'en')
                 then 'Backlog ordering' else 'Ordinamento del backlog' end,
            array['element.read', 'backlog.rank'], '{unit}', true)
    on conflict do nothing;
  end loop;
end $$;
