-- La sessione decide la modalità di simulazione per ogni richiesta, anche dopo un aggiornamento.
alter table sessions add column impersonation_read_only boolean not null default false;
