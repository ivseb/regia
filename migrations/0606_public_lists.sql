-- Gli elenchi pubblici che dicono quali problemi sono usati in attacchi reali e quanto è probabile che altri lo
-- diventino. Sono uguali per tutte le organizzazioni: una copia sola, che scrive il ruolo proprietario.
create table exploited_problems (
    cve text primary key,
    added_on date not null,
    -- Usato anche da chi blocca i dati e chiede un riscatto.
    ransomware boolean not null default false
);
-- Solo i problemi che qualche applicazione ha: l'elenco completo supera le quattrocentomila righe e cambia ogni giorno.
create table exploit_scores (
    cve text primary key,
    score real not null check (score between 0 and 1)
);
create table public_lists (
    name text primary key check (name in ('exploited', 'scores')),
    -- tried_at è l'ultimo tentativo, read_at l'ultima lettura riuscita.
    tried_at timestamptz,
    read_at timestamptz,
    entries int not null default 0,
    problem text not null default '' check (problem in ('', 'network', 'answer', 'content'))
);
insert into public_lists (name) values ('exploited'), ('scores');
grant select on exploited_problems, exploit_scores, public_lists to mytrack_app;

-- Ogni organizzazione sceglie se usarli.
alter table vuln_policy add column public_lists boolean not null default false;

-- Quando si è avvisato che un problema è usato in attacchi: una volta sola. Quelli già noti non diventano una valanga.
alter table findings add column exploited_told_at timestamptz;
update findings set exploited_told_at = now() where kev;
create index findings_exploited_untold on findings (tenant_id) where kev and exploited_told_at is null;
