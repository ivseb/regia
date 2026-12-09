-- Ondata 4 (C12): i punti «Ratifica» dell'ordine del giorno. Alla convocazione di una seduta di un organo che ratifica
-- le decisioni prese fuori seduta (governance_bodies.ratify_offsession, 0337), Regia aggiunge un punto per elemento
-- con le decisioni da ratificare; l'esito del punto le segna ratificate o no (approval_steps.ratification_outcome).
alter table meeting_items drop constraint if exists meeting_items_purpose_check;
alter table meeting_items add constraint meeting_items_purpose_check
  check (purpose in ('decisione', 'revisione_a_posteriori', 'campione', 'informazione', 'revoca', 'ratifica'));
