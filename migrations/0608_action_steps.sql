-- Una richiesta della sicurezza si segue dall'inizio alla fine: chi la prende in carico, chi dice di averla fatta e il
-- controllo che lo conferma. Una correzione la chiude il controllo successivo, non la parola di una persona.
alter table security_asks
    -- Che cosa si è chiesto di correggere: [{cve, package, fixed_in, summary, kev}]. Serve a dire quanto ne resta.
    add column problems jsonb not null default '[]' check (jsonb_typeof(problems) = 'array'),
    add column due_on date,
    add column taken_by uuid,
    add column taken_at timestamptz,
    add column done_by uuid,
    add column done_at timestamptz,
    -- La data che chi risponde vorrebbe al posto di due_on, finché la sicurezza non dice sì o no.
    add column wanted_on date,
    -- L'ultima cosa detta da chi risponde (said) e dalla sicurezza (reply).
    add column said text not null default '' check (length(said) <= 2000),
    add column reply text not null default '' check (length(reply) <= 2000),
    -- Quando un controllo l'ha trovata ancora lì dopo che era stata data per fatta, e in quali ambienti.
    add column found_at timestamptz,
    add column found_where text[] not null default '{}',
    -- Come è finita: checked, un controllo non trova più il problema; accepted, il rischio è stato accettato o il
    -- problema non conta; seen, la sicurezza ha visto la risposta; withdrawn, la sicurezza l'ha ritirata.
    add column outcome text not null default '' check (outcome in ('', 'checked', 'accepted', 'seen', 'withdrawn')),
    add foreign key (tenant_id, taken_by) references members(tenant_id, id),
    add foreign key (tenant_id, done_by) references members(tenant_id, id),
    add check (outcome = '' or closed_at is not null);
create index security_asks_taken_by on security_asks (tenant_id, taken_by) where taken_by is not null;
create index security_asks_done_by on security_asks (tenant_id, done_by) where done_by is not null;

-- Finora una risposta bastava a poter chiedere di nuovo, quindi della stessa cosa possono esserci più richieste non
-- chiuse: resta aperta la più recente.
update security_asks a set closed_at = a.answered_at, outcome = 'seen'
where a.closed_at is null and a.answered_at is not null and exists (
    select 1 from security_asks b where b.tenant_id = a.tenant_id and b.kind = a.kind and b.application_id = a.application_id
      and b.deployment_id is not distinct from a.deployment_id and b.exception_id is not distinct from a.exception_id
      and b.closed_at is null and (b.asked_at, b.id) > (a.asked_at, a.id));
update security_asks set outcome = 'seen' where closed_at is not null and outcome = '';

drop index security_asks_open;
create unique index security_asks_open on security_asks (tenant_id, kind, application_id,
    coalesce(deployment_id, exception_id, '00000000-0000-0000-0000-000000000000'::uuid)) where closed_at is null;
