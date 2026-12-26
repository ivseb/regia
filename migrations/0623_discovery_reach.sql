-- Dove tocca un lavoro: una domanda al codice che parte da una o più applicazioni del catalogo e segue i collegamenti
-- scritti in Architettura. start sono le applicazioni di partenza; l'esito di ogni applicazione sta in result, che si
-- riempie mentre si guarda: se il servizio si ferma a metà non si ricomincia da capo.
alter table discovery_lookups
    add column kind text not null default 'question' check (kind in ('question', 'reach')),
    add column start uuid[] not null default '{}' check (cardinality(start) <= 5);
alter table discovery_lookups drop constraint discovery_lookups_outcome_check;
alter table discovery_lookups add constraint discovery_lookups_outcome_check check (outcome in ('', 'yes', 'partial', 'no', 'reach'));
