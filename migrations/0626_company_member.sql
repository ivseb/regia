-- Chi appartiene solo alla società legge ciò che è della società, commenta e apre richieste; non lo modifica.
--
-- Prima la società dava a tutti «Collaboratore», lo stesso ruolo di chi sta in un team: chiunque modificava le
-- richieste e i progetti senza un reparto responsabile, anche chi altrove legge soltanto. Il ruolo nuovo nasce in
-- ogni organizzazione e prende il posto di «Collaboratore» solo sulla società: un'altra scelta fatta
-- dall'organizzazione resta. Dall'organigramma si può tornare a «Collaboratore».
do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    insert into roles (tenant_id, key, name, permissions, scopes)
    values (t, 'company_member',
            case when exists (select from tenant_language where tenant_id = t and locale = 'en')
                 then 'Company member' else 'Persona della società' end,
            array['element.read', 'comment.write', 'request.open'], '{unit}')
    on conflict do nothing;
    update org_units u set member_role_id = n.id
      from roles old, roles n
     where u.tenant_id = t and u.kind = 'company'
       and old.tenant_id = t and old.id = u.member_role_id and old.key = 'contributor'
       and n.tenant_id = t and n.key = 'company_member';
  end loop;
end $$;
