-- Registro delle modifiche di configurazione (docs/sviluppo/registro-config.md).
--
-- Nessuna tabella nuova: un indice sul primo segmento dell'azione («process», «devsecops»...)
-- e una funzione di ricerca che filtra per area (elenco di prefissi di azione) e, se serve, per
-- oggetto (id delle entità e chiave nel payload). Il registro può essere molto grande: le
-- azioni di contenuto (element.*, comment.*) sono la maggior parte e l'indice le salta.

create index if not exists audit_log_testa_idx
  on audit_log (tenant_id, (split_part(action, '.', 1)), seq desc);

create or replace function audit_search_area(
  p_before bigint, p_limit int, p_action text, p_entity_type text, p_entity uuid,
  p_actor uuid, p_from timestamptz, p_to timestamptz,
  p_prefixes text[], p_entities uuid[], p_key text)
returns table (seq bigint, at timestamptz, actor_account_id uuid, actor_member_id uuid, action text, entity_type text, entity_id uuid, payload jsonb)
language plpgsql stable security definer set search_path = public, pg_temp as $$
declare
  v_heads text[];
begin
  if app_tenant() is null then
    return;
  end if;
  select coalesce(array_agg(distinct split_part(p, '.', 1)), '{}') into v_heads from unnest(coalesce(p_prefixes, '{}')) p;
  return query
  select a.seq, a.at, a.actor_account_id, a.actor_member_id, a.action, a.entity_type, a.entity_id, a.payload
  from audit_log a
  where a.tenant_id = app_tenant()
    and (p_before is null or a.seq < p_before)
    and (p_prefixes is null or (
         split_part(a.action, '.', 1) = any (v_heads)
         and exists (select 1 from unnest(p_prefixes) p where a.action = p or left(a.action, length(p) + 1) = p || '.')))
    and (p_action is null or a.action = p_action or a.action like p_action || '.%')
    and (p_entity_type is null or a.entity_type = p_entity_type)
    and (p_entity is null or a.entity_id = p_entity)
    and (p_entities is null and p_key is null
         or a.entity_id = any (coalesce(p_entities, '{}'))
         or (p_key is not null and (a.payload->>'key' = p_key or a.payload->>'entry' = p_key)))
    and (p_actor is null or a.actor_member_id = p_actor)
    and (p_from is null or a.at >= p_from)
    and (p_to is null or a.at < p_to)
  order by a.seq desc
  limit least(greatest(p_limit, 1), 500);
end
$$;
revoke all on function audit_search_area(bigint, int, text, text, uuid, uuid, timestamptz, timestamptz, text[], uuid[], text) from public;
grant execute on function audit_search_area(bigint, int, text, text, uuid, uuid, timestamptz, timestamptz, text[], uuid[], text) to mytrack_app;
