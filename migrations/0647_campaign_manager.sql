-- Le campagne delle richieste hanno un permesso loro. Prima le gestiva solo chi governa il portafoglio, mentre il periodo
-- in cui si propongono le richieste lo decide chi segue la domanda.
--
-- Il ruolo nasce in ogni organizzazione ed è assegnato al gruppo «Demand management», se c'è: da lì si toglie o si dà ad
-- altri. Chi governa il portafoglio continua a gestirle.
do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    insert into roles (tenant_id, key, name, permissions)
    values (t, 'campaign_manager',
            case when exists (select from tenant_language where tenant_id = t and locale = 'en')
                 then 'Campaign manager' else 'Gestore delle campagne' end,
            array['element.read', 'comment.write', 'demand.campaigns'])
    on conflict do nothing;
    insert into role_assignments (tenant_id, role_id, group_id)
    select t, r.id, g.id from roles r join groups g on g.tenant_id = r.tenant_id
     where r.tenant_id = t and r.key = 'campaign_manager' and lower(btrim(g.name)) = 'demand management'
       and not exists (select from role_assignments x where x.tenant_id = t and x.role_id = r.id and x.group_id = g.id);
  end loop;
end $$;
