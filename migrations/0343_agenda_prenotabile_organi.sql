-- Ondata 5, agente B: l'agenda prenotabile degli organi (C10).
--  * un organo può essere «prenotabile»: pubblica delle finestre e chi porta un'iniziativa ne prenota una;
--  * slot_minutes: quanto dura lo spazio di una iniziativa dentro una finestra; outcome_days: i giorni
--    proposti per la data in cui l'organo promette l'esito (le linee guida) dopo l'incontro;
--  * una finestra è una seduta pianificata con capacity (quante iniziative ci stanno); capacity nulla =
--    seduta normale, non prenotabile. duration_minutes: quanto dura la finestra intera.
alter table governance_bodies
  add column bookable boolean not null default false,
  add column slot_minutes int not null default 30 check (slot_minutes between 5 and 240),
  add column outcome_days int not null default 10 check (outcome_days between 1 and 120);
alter table meetings
  add column capacity int check (capacity is null or capacity between 1 and 50),
  add column duration_minutes int check (duration_minutes is null or duration_minutes between 5 and 720);
create index meetings_slots_idx on meetings (tenant_id, body_id, scheduled_at) where capacity is not null;
