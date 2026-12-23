-- La chiave con cui la pipeline di un'applicazione scrive a Regia. Vale solo per gli invii di quell'applicazione e non
-- dipende dai permessi di chi l'ha creata: se cambia lavoro, la pipeline continua. created_by dice a chi attribuire gli
-- invii nel registro.
create table pipeline_keys (
    tenant_id uuid not null default app_tenant(),
    id uuid not null default gen_random_uuid(),
    application_id uuid not null,
    token_hash bytea not null unique,
    hint text not null,
    created_by uuid not null,
    created_at timestamptz not null default now(),
    expires_at timestamptz not null,
    last_used_at timestamptz,
    revoked_at timestamptz,
    revoked_by uuid,
    -- L'avviso che sta per scadere ('soon') o è scaduta ('ended'): uno per volta.
    expiry_notice text not null default '' check (expiry_notice in ('', 'soon', 'ended')),
    primary key (tenant_id, id),
    foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete cascade,
    foreign key (tenant_id, created_by) references members (tenant_id, id),
    foreign key (tenant_id, revoked_by) references members (tenant_id, id)
);
create index pipeline_keys_application on pipeline_keys (tenant_id, application_id);
create index pipeline_keys_created_by on pipeline_keys (tenant_id, created_by);
create index pipeline_keys_revoked_by on pipeline_keys (tenant_id, revoked_by) where revoked_by is not null;
select enable_tenant_rls('pipeline_keys');
grant select, insert, update on pipeline_keys to mytrack_app;

-- Riconosce una chiave prima che si sappia di quale organizzazione è, come api_token_use.
create function pipeline_key_use(p_hash bytea) returns table (tenant_id uuid, key_id uuid, application_id uuid, member_id uuid, account_id uuid, member_type text, slug text, name text)
    language plpgsql security definer set search_path to 'public', 'pg_temp' as $$
begin
  update pipeline_keys k set last_used_at = now()
    where k.token_hash = p_hash and k.revoked_at is null and k.expires_at > now()
      and (k.last_used_at is null or k.last_used_at < now() - interval '1 minute');
  return query
    select k.tenant_id, k.id, k.application_id, m.id, m.account_id, m.member_type, t.slug, t.name
    from pipeline_keys k
    join members m on m.tenant_id = k.tenant_id and m.id = k.created_by and m.account_id is not null
    join tenants t on t.id = k.tenant_id and t.status = 'active'
    join elements e on e.tenant_id = k.tenant_id and e.id = k.application_id and e.deleted_at is null
    where k.token_hash = p_hash and k.revoked_at is null and k.expires_at > now();
end $$;
revoke all on function pipeline_key_use(bytea) from public;
grant execute on function pipeline_key_use(bytea) to mytrack_app;

-- L'ultimo silenzio di cui si è avvisato: è la data dell'ultimo invio di allora. Se il servizio riprende e si ferma di
-- nuovo, si avvisa di nuovo.
alter table services add column silence_told timestamptz;
