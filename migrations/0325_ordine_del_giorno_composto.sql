-- Ondata 3, agente B: l'ordine del giorno composto da Regia, per ogni organo.
--  * auto_agenda: quando nasce un passo di approvazione dell'organo, l'elemento si iscrive alla
--    prossima seduta; alla convocazione Regia aggiunge i punti che dipendono dai dati.
--  * sample_size: quanti elementi a campione l'organo rivede a ogni seduta (change standard eseguiti).
--  * purpose: a che titolo un punto è all'ordine del giorno.
alter table governance_bodies
  add column auto_agenda boolean not null default false,
  add column sample_size int not null default 0 check (sample_size between 0 and 50);
alter table meeting_items
  add column purpose text not null default 'decisione'
    check (purpose in ('decisione', 'revisione_a_posteriori', 'campione', 'informazione', 'revoca'));
create index meeting_items_purpose_idx on meeting_items (tenant_id, purpose, element_id);
