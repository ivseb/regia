-- Registro delle esecuzioni delle automazioni (docs/sviluppo/automazioni.md, «Pagina delle
-- esecuzioni»). Una riga ogni volta che una regola di processo scatta su un elemento e fa
-- qualcosa: sugli eventi (creazione, fasi, cambio di campo) e nei giri a tempo e periodici.
--
--   status   applied      tutte le azioni sono andate (anche «senza effetto» non conta)
--            not_applied  almeno un'azione non si è potuta applicare: il motivo è in note
--            error        il giro a tempo è fallito: gli effetti sono annullati, il motivo è in note
--   note     le note delle azioni, come nella storia dell'elemento, unite da «; »
--   system   l'esecuzione viene dal lavoratore (nessuna persona l'ha causata)
--
-- Le regole che non scattano (condizione falsa) non lasciano righe: per le regole a tempo
-- restano in rule_runs come «skipped», che serve solo all'idempotenza.
create table automation_log (
  tenant_id uuid not null,
  id bigint generated always as identity,
  at timestamptz not null default now(),
  process_id uuid,
  version integer,
  rule_key text not null check (length(rule_key) <= 64),
  rule_name text not null default '' check (length(rule_name) <= 200),
  event text not null default '' check (length(event) <= 200),
  element_id uuid not null,
  occurrence text not null default '' check (length(occurrence) <= 40),
  status text not null check (status in ('applied', 'not_applied', 'error')),
  note text not null default '' check (length(note) <= 1000),
  system boolean not null default false,
  actor_id uuid,
  primary key (tenant_id, id),
  foreign key (tenant_id, process_id) references process_definitions (tenant_id, id) on delete set null (process_id),
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, actor_id) references members (tenant_id, id) on delete set null (actor_id)
);
create index on automation_log (tenant_id, id desc);
create index on automation_log (tenant_id, process_id, id desc);
create index on automation_log (tenant_id, status, id desc) where status <> 'applied';
create index on automation_log (tenant_id, element_id);
create index on automation_log (tenant_id, actor_id);
select enable_tenant_rls('automation_log');

-- Le esecuzioni già registrate prima del registro: le voci «rule» della storia degli elementi
-- (una per azione, raggruppate per regola, elemento e istante) e gli errori dei giri a tempo,
-- che non lasciano voci nella storia perché i loro effetti si annullano.
with g as (
  select a.tenant_id, a.element_id, a.field_key as rule_key, a.created_at,
         (array_agg(a.actor_id order by a.id))[1] as actor_id,
         max(a.added->>'rule') as rule_name,
         max(a.added->>'event') as event,
         max(a.added->>'process_id') as process_id,
         max(a.added->>'version') as version,
         max(a.added->>'occurrence') as occurrence,
         bool_or(a.added->>'system' = 'true') as system,
         string_agg(nullif(a.added->>'note', ''), '; ' order by a.id) as note,
         bool_or(coalesce(a.added->>'note', '') like 'non applicata:%') as not_applied
  from activities a
  where a.kind = 'rule' and a.field_key is not null and jsonb_typeof(a.added) = 'object'
  group by a.tenant_id, a.element_id, a.field_key, a.created_at
), storia as (
  select g.tenant_id, g.created_at as at, p.id as process_id,
         case when g.version ~ '^[0-9]{1,9}$' then g.version::integer end as version,
         left(g.rule_key, 64) as rule_key, left(coalesce(g.rule_name, g.rule_key), 200) as rule_name,
         left(coalesce(g.event, ''), 200) as event, g.element_id, left(coalesce(g.occurrence, ''), 40) as occurrence,
         case when g.not_applied then 'not_applied' else 'applied' end as status,
         left(coalesce(g.note, ''), 1000) as note, coalesce(g.system, false) as system, m.id as actor_id
  from g
  join elements e on e.tenant_id = g.tenant_id and e.id = g.element_id
  left join process_definitions p on p.tenant_id = g.tenant_id and p.id::text = g.process_id
  left join members m on m.tenant_id = g.tenant_id and m.id = g.actor_id
), errori as (
  select rr.tenant_id, rr.fired_at as at, rr.process_id, v.number as version, rr.rule_key, rr.rule_key as rule_name,
         rr.event, rr.element_id, rr.occurrence, 'error' as status, rr.note, true as system, null::uuid as actor_id
  from rule_runs rr
  left join process_versions v on v.tenant_id = rr.tenant_id and v.id = rr.version_id
  where rr.status = 'error'
)
insert into automation_log (tenant_id, at, process_id, version, rule_key, rule_name, event, element_id, occurrence, status, note, system, actor_id)
select * from (select * from storia union all select * from errori) x
order by x.at;
