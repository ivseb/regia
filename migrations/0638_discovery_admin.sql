-- Chi amministra l'organizzazione vede sempre ogni Discovery, comprese le fonti personali: senza invito, codice o motivo.
create function discovery_admin(p_member uuid) returns boolean
    language sql stable as $$
  select exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
    where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.revoked_at is null
      and assignment_active(ra.valid_from, ra.expires_at)
      and ro.permissions && array['*', 'tenant.admin']
      and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member))
$$;

create or replace function discovery_visible(d uuid) returns boolean
    language sql stable as $$
 select exists (select from discoveries where id=d and owner_id=app_member())
 or discovery_access_of(d, app_member()) <> ''
 or discovery_admin(app_member())
$$;

drop policy discovery_source_read on discovery_sources;
create policy discovery_source_read on discovery_sources as restrictive for select using (
    discovery_visible(discovery_id) and (not private or author_id = app_member() or discovery_admin(app_member())));

-- Da qui la tabella tiene solo il motivo con cui chi amministra modifica una Discovery a cui non partecipa: si scrive una
-- volta per sessione, e chi legge soltanto non ne ha bisogno.
comment on table discovery_overrides is 'Motivo con cui chi amministra modifica una Discovery a cui non partecipa, una volta per sessione';
