-- Simulare un utente (docs/simula-utente.md): chi amministra l'organizzazione entra nei panni di
-- un'altra persona per mostrare che cosa vede e che cosa può fare, e torna se stesso con un clic. La sessione
-- resta la sua: qui si segna solo l'account che sta simulando. Vale nell'organizzazione attiva della sessione
-- e finché chi simula ne resta amministratore (auth.Authenticate lo ricontrolla a ogni richiesta).
alter table sessions add column impersonated_account_id uuid references accounts(id) on delete set null;
create index on sessions (impersonated_account_id) where impersonated_account_id is not null;
