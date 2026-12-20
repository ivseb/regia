-- Chi entra nell'organizzazione entra anche nella società, l'unità in cima all'albero, con il ruolo
-- d'appartenenza che la società indica: così un'organizzazione piccola lavora senza configurare niente.
-- Vale solo se la società ha un ruolo d'appartenenza scelto (le organizzazioni nuove nascono con
-- Collaboratore, tenant.Create); le persone dei fornitori, i richiedenti e gli account di servizio no.
-- La quota è 0%: l'appartenenza alla società non conta nella capacità dei team.
create function members_join_company() returns trigger
    language plpgsql
    as $$
begin
  if new.member_type = 'standard' then
    insert into unit_members (tenant_id, unit_id, member_id, allocation_pct)
    select u.tenant_id, u.id, new.id, 0 from org_units u
    where u.tenant_id = new.tenant_id and u.kind = 'company' and u.parent_id is null
      and not u.archived and u.member_role_id is not null
    on conflict do nothing;
  end if;
  return null;
end $$;

create trigger members_join_company after insert on members
    for each row execute function members_join_company();
