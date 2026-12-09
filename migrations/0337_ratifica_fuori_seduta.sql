-- Ratifica in seduta delle decisioni prese fuori seduta (C12). Un organo con ratify_offsession vede tornare alla seduta
-- successiva le decisioni che ha preso fuori seduta (passi di approvazione senza seduta): la seduta le ratifica o no.
-- La non ratifica non annulla nulla da sola: lascia un fatto, un'attivita' e una notifica.
-- ratify_offsession_from: da quando l'organo ratifica (si imposta quando l'impostazione si accende): le decisioni
-- fuori seduta di prima non tornano in seduta tutte insieme.
alter table governance_bodies
  add column ratify_offsession boolean not null default false,
  add column ratify_offsession_from timestamptz;

alter table approval_steps
  add column ratified_meeting_id uuid,
  add column ratified_at timestamptz,
  add column ratification_outcome text,
  add constraint approval_steps_ratification_outcome_ck check (ratification_outcome is null or ratification_outcome in ('ratificata','non_ratificata')),
  add constraint approval_steps_ratified_meeting_fk foreign key (tenant_id, ratified_meeting_id) references meetings (tenant_id, id) on delete set null (ratified_meeting_id);
create index on approval_steps (tenant_id, ratified_meeting_id);
-- Le decisioni da ratificare: prese da un organo, fuori seduta, non ancora ratificate.
create index approval_steps_to_ratify_idx on approval_steps (tenant_id, approver_body_id, decided_at)
  where meeting_id is null and ratification_outcome is null and decision in ('approved','approved_with_conditions','rejected');
