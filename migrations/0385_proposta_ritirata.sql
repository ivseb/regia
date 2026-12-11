-- Una proposta a un organo si può ritirare finché è in attesa: nuovo stato «withdrawn».
alter table meeting_proposals drop constraint meeting_proposals_status_check;
alter table meeting_proposals add constraint meeting_proposals_status_check check (status in ('open', 'added', 'declined', 'withdrawn'));
