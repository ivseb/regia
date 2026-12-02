-- Terza ondata di correzioni di usabilità, progetti e fornitori (verifica di usabilità, G24 e G27).
--
-- G27: la scadenza del progetto. Prima veniva solo dalle richieste collegate (scadenza normativa o
-- data desiderata): un progetto nato da zero restava «Nessuna scadenza» per sempre e il semaforo
-- «La previsione supera la scadenza» non scattava mai. Ora il progetto ha la sua; se manca vale
-- ancora quella delle richieste.
alter table ext_project add column deadline date;

-- G24: SAL e deliverable accettati per errore si correggono. «Annulla l'accettazione» li riporta a
-- respinti (il SAL non conta più e il fornitore ne dichiara un altro; il deliverable torna da
-- consegnare) e lascia qui chi l'ha fatto, quando e perché. La decisione di prima resta nelle
-- colonne decided_*, la storia completa nell'attività e nel registro.
alter table ext_progress_claim add column revoked_by uuid;
alter table ext_progress_claim add column revoked_at timestamptz;
alter table ext_progress_claim add column revoke_note text not null default '' check (length(revoke_note) <= 2000);
alter table ext_progress_claim add constraint ext_progress_claim_revoked_by_fk
  foreign key (tenant_id, revoked_by) references members (tenant_id, id) on delete set null (revoked_by);
create index on ext_progress_claim (tenant_id, revoked_by);

alter table ext_deliverable add column revoked_by uuid;
alter table ext_deliverable add column revoked_at timestamptz;
alter table ext_deliverable add column revoke_note text not null default '' check (length(revoke_note) <= 2000);
alter table ext_deliverable add constraint ext_deliverable_revoked_by_fk
  foreign key (tenant_id, revoked_by) references members (tenant_id, id) on delete set null (revoked_by);
create index on ext_deliverable (tenant_id, revoked_by);
