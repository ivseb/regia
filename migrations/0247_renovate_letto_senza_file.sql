-- «Rileggi dal repository» senza file di Renovate: prima si cancellava la riga, e Regia non
-- distingueva «letto, il file non c'è» da «mai letto». Ora la lettura resta, con found = false e
-- il contenuto vuoto; chi legge il file guarda solo le righe con found.
alter table renovate_repo_configs add column found boolean not null default true;
