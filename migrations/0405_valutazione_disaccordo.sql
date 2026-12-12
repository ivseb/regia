-- Disaccordo sull'esito di una valutazione: chi l'ha chiesta non è d'accordo e la valutazione sale al livello
-- sopra chi ha deciso (il responsabile del team valutatore), che conferma l'esito o lo cambia. Un disaccordo per
-- valutazione: la decisione del livello sopra chiude. Finché è aperto la valutazione conta come aperta per i cancelli.
alter table ext_review
  add column dispute_at timestamptz,
  add column dispute_by uuid,
  add column dispute_note text not null default '',
  add column dispute_decided_at timestamptz,
  add column dispute_decided_by uuid,
  add column dispute_decision text check (dispute_decision in ('confirmed', 'changed')),
  add column dispute_decision_note text not null default '',
  add column dispute_previous_label text not null default '';
alter table ext_review add constraint ext_review_dispute_by_fk
  foreign key (tenant_id, dispute_by) references members (tenant_id, id) on delete set null (dispute_by);
alter table ext_review add constraint ext_review_dispute_decided_by_fk
  foreign key (tenant_id, dispute_decided_by) references members (tenant_id, id) on delete set null (dispute_decided_by);
create index on ext_review (tenant_id, dispute_by);
create index on ext_review (tenant_id, dispute_decided_by);
-- La coda di chi decide: i disaccordi aperti.
create index ext_review_dispute_idx on ext_review (tenant_id, team_id) where dispute_at is not null and dispute_decided_at is null;
