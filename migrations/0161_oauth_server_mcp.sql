-- Autorizzazione OAuth 2.1 per il server MCP (docs/ai-mcp.md «Collegare con OAuth»,
-- docs/sviluppo/ai.md «OAuth del server MCP»).
--
-- Regia fa da authorization server per il proprio server MCP (la «risorsa protetta»):
-- registrazione dinamica dei client pubblici (RFC 7591), codice di autorizzazione con PKCE S256,
-- access token brevi legati alla risorsa (RFC 8707) e refresh token che ruotano a ogni uso.
-- Il token OAuth vale come un token personale: stessa persona, stessa organizzazione, stessi
-- permessi di adesso (ridotti alla sola lettura se la persona ha scelto così), solo sul server MCP.
--
-- Tabelle globali (come accounts e sessions, senza tenant_id né RLS per tenant): impostazioni
-- dell'istanza, client registrati e richieste in attesa del consenso, che nascono prima di sapere
-- l'organizzazione. Tabelle del tenant, con la RLS: interruttore dell'organizzazione, consensi
-- («grant») e token. Dei token si conserva solo lo sha256, come per i token personali.

-- Impostazioni dell'istanza (una riga sola): le cambia il superamministratore.
create table oauth_settings (
  id boolean primary key default true check (id),
  -- enabled: tutto l'OAuth del server MCP (spento = niente metadati, niente consensi, token rifiutati).
  enabled boolean not null default true,
  -- registration_enabled: la registrazione dinamica dei client (spenta = i client già registrati restano).
  registration_enabled boolean not null default true,
  updated_at timestamptz not null default now(),
  updated_by uuid references accounts(id) on delete set null
);
insert into oauth_settings (id) values (true);
revoke insert, delete on oauth_settings from mytrack_app;

-- Client registrati (pubblici: nessun segreto, l'identità la dà il redirect_uri registrato).
create table oauth_clients (
  id uuid primary key default gen_random_uuid(),   -- è il client_id
  name text not null check (char_length(name) between 1 and 100),
  client_uri text,
  software_id text,
  software_version text,
  redirect_uris text[] not null check (cardinality(redirect_uris) between 1 and 5),
  created_at timestamptz not null default now(),
  created_ip inet,
  -- Ultimo consenso o ultimo token emesso: un client mai usato si cancella dopo un giorno.
  last_used_at timestamptz,
  revoked_at timestamptz,
  revoked_by uuid references accounts(id) on delete set null
);
create index on oauth_clients (created_at);

-- Richieste di autorizzazione in attesa del consenso (dieci minuti). Si legano all'account che
-- le apre per primo; il consenso le consuma.
create table oauth_requests (
  id uuid primary key default gen_random_uuid(),
  client_id uuid not null references oauth_clients(id) on delete cascade,
  redirect_uri text not null,
  state text,
  code_challenge text not null,
  scope text not null default '',
  resource text not null,
  account_id uuid references accounts(id) on delete cascade,
  created_ip inet,
  expires_at timestamptz not null,
  created_at timestamptz not null default now()
);
create index on oauth_requests (expires_at);

-- Interruttore dell'organizzazione (senza riga = acceso, se il server MCP è acceso).
create table mcp_oauth_settings (
  tenant_id uuid primary key references tenants(id) on delete cascade,
  enabled boolean not null default true,
  updated_at timestamptz not null default now()
);
select enable_tenant_rls('mcp_oauth_settings');

-- Consensi: un client collegato da una persona in un'organizzazione («App collegate»).
create table oauth_grants (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  member_id uuid not null,
  client_id uuid not null references oauth_clients(id) on delete cascade,
  read_only boolean not null,
  -- La risorsa (audience) dei token: l'indirizzo canonico del server MCP.
  resource text not null,
  created_at timestamptz not null default now(),
  -- Durata massima del collegamento: poi serve un nuovo consenso.
  expires_at timestamptz not null,
  last_used_at timestamptz,
  revoked_at timestamptz,
  -- person, admin, platform, reuse (refresh token riusato), code_reuse (codice riusato), client.
  revoked_reason text,
  primary key (tenant_id, id),
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade
);
create unique index oauth_grants_active_uq on oauth_grants (tenant_id, member_id, client_id) where revoked_at is null;
create index on oauth_grants (tenant_id, client_id);
select enable_tenant_rls('oauth_grants');

-- Codici di autorizzazione, access token e refresh token di un consenso (solo lo sha256).
create table oauth_tokens (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  grant_id uuid not null,
  kind text not null check (kind in ('code', 'access', 'refresh')),
  token_hash bytea not null unique,
  -- Solo per i codici: redirect e sfida PKCE della richiesta.
  redirect_uri text,
  code_challenge text,
  expires_at timestamptz not null,
  -- Codice scambiato o refresh token già ruotato: un secondo uso revoca il consenso.
  used_at timestamptz,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, grant_id) references oauth_grants (tenant_id, id) on delete cascade,
  check ((kind = 'code') = (redirect_uri is not null and code_challenge is not null))
);
create index on oauth_tokens (tenant_id, grant_id);
select enable_tenant_rls('oauth_tokens');

-- Il token arriva prima di sapere l'organizzazione (endpoint token, revoca, richieste MCP):
-- questa funzione dice solo a quale tenant appartiene l'impronta; il resto passa dalla RLS.
create or replace function oauth_token_tenant(p_hash bytea) returns uuid
language sql stable security definer set search_path = public, pg_temp as $$
  select tenant_id from oauth_tokens where token_hash = p_hash
$$;
revoke all on function oauth_token_tenant(bytea) from public;
grant execute on function oauth_token_tenant(bytea) to mytrack_app;

-- Pulizia periodica (con le sessioni scadute): richieste scadute, token scaduti da un giorno,
-- consensi revocati o scaduti da 90 giorni, client mai usati dopo un giorno, client revocati da 90.
create or replace function oauth_purge() returns bigint
language plpgsql volatile security definer set search_path = public, pg_temp as $$
declare
  n bigint := 0;
  c bigint;
begin
  delete from oauth_requests where expires_at < now();
  get diagnostics c = row_count; n := n + c;
  delete from oauth_tokens where expires_at < now() - interval '1 day';
  get diagnostics c = row_count; n := n + c;
  delete from oauth_grants where (revoked_at is not null and revoked_at < now() - interval '90 days')
    or expires_at < now() - interval '90 days';
  get diagnostics c = row_count; n := n + c;
  delete from oauth_clients cl where cl.last_used_at is null and cl.created_at < now() - interval '1 day'
    and not exists (select 1 from oauth_grants g where g.client_id = cl.id);
  get diagnostics c = row_count; n := n + c;
  delete from oauth_clients where revoked_at < now() - interval '90 days';
  get diagnostics c = row_count; n := n + c;
  return n;
end $$;
revoke all on function oauth_purge() from public;
grant execute on function oauth_purge() to mytrack_app;

-- Consensi attivi per client in tutte le organizzazioni (solo numeri, per il superamministratore).
create or replace function oauth_client_usage() returns table (client_id uuid, grants bigint)
language sql stable security definer set search_path = public, pg_temp as $$
  select client_id, count(*) from oauth_grants where revoked_at is null and expires_at > now() group by client_id
$$;
revoke all on function oauth_client_usage() from public;
grant execute on function oauth_client_usage() to mytrack_app;
