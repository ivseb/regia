-- Un rilascio ha appena detto che l'installazione si raggiunge da Internet e prima non risultava: resta scritto quando,
-- finché chi ne risponde e la sicurezza non sono stati avvisati.
alter table installations add column opened_at timestamptz;
create index installations_opened on installations (tenant_id) where opened_at is not null;

-- Quando si è avvisato che la versione è in uso senza il via libera: una volta sola.
alter table deployments add column approval_told_at timestamptz;
-- Le versioni già in uso si leggono in «Sicurezza in sintesi»: al primo giro non diventano una valanga di avvisi.
update deployments set approval_told_at = now() where started_at > now() - interval '8 days';
