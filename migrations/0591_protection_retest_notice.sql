-- L'avviso che la prova di una protezione sta per scadere ('soon') o è scaduta ('ended'): uno per volta, e si ricomincia
-- quando qualcuno la riprova.
alter table protections add column retest_notice text not null default '' check (retest_notice in ('', 'soon', 'ended'));
