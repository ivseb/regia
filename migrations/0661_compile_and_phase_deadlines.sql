-- Chi compila una valutazione ha un suo termine, distinto da quello del team che la esamina: senza, un questionario lasciato
-- a metà non risulta in ritardo per nessuno. Vuoto = nessun termine. Il termine vale per le valutazioni aperte da ora in poi.
alter table review_types add column compile_days integer check (compile_days between 1 and 250);
-- Chi altro si avvisa quando la valutazione è in ritardo, e dopo quanti giorni lavorativi: ruoli sulla richiesta o sul progetto.
alter table review_types add column watch_days integer check (watch_days between 1 and 120);
alter table review_types add column watch_roles text[] not null default '{}';

alter table ext_review add column compile_due_on date;
alter table ext_review add column compile_reminded_at timestamptz;
alter table ext_review add column compile_overdue_at timestamptz;
alter table ext_review add column watched_at timestamptz;
create index ext_review_compile_due on ext_review (tenant_id, compile_due_on)
    where compile_due_on is not null and stage in ('compile', 'clarification');

-- Quando un elemento resta in una fase oltre il limite del suo processo l'avviso parte una volta per permanenza:
-- tornandoci più tardi il conto riparte.
create table phase_limit_notices (
    tenant_id uuid not null references tenants(id) on delete cascade,
    element_id uuid not null,
    phase_since timestamptz not null,
    notified_at timestamptz not null default now(),
    primary key (tenant_id, element_id),
    foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade
);
select enable_tenant_rls('phase_limit_notices');
grant select, insert, update, delete on phase_limit_notices to mytrack_app;
