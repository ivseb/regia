-- Un'analisi può arrivare da un foglio importato da una persona: vale come le altre per i problemi trovati, ma non dice
-- niente su quanto spesso la pipeline manda dati.
alter table vuln_reports add column imported boolean not null default false;
