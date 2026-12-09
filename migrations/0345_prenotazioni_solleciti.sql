-- Ondata 5, agente B: solleciti dell'esito promesso e milestone del piano.
--  * remind_before_at / remind_after_at: quando è partito il sollecito del giorno prima e di quello dopo la
--    scadenza (una volta sola); si azzerano se la data promessa cambia;
--  * delivered_late: l'esito è arrivato dopo la data promessa (resta visibile come tale, per gli indicatori);
--  * milestone_id: la milestone «Esito <organo>» creata nel piano del progetto.
alter table meeting_bookings
  add column remind_before_at timestamptz,
  add column remind_after_at timestamptz,
  add column delivered_late boolean,
  add column milestone_id uuid,
  add foreign key (tenant_id, milestone_id) references elements (tenant_id, id) on delete set null (milestone_id);
create index meeting_bookings_milestone_idx on meeting_bookings (tenant_id, milestone_id) where milestone_id is not null;
