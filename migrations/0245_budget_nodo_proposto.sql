-- Un solo budget: il nodo da cui attinge il budget di una richiesta si propone dall'unità richiedente.
-- Il segno distingue il collegamento proposto in automatico da quello scelto a mano; i budget
-- esistenti restano come sono (nessun ricollegamento di dati).
alter table budgets add column allocation_auto boolean not null default false;
-- Chi scollega il nodo a mano non se lo vede riproporre all'invio.
alter table budgets add column allocation_declined boolean not null default false;
