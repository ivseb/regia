-- L'attivazione successiva del secondo fattore non dimostra come è stato emesso un vecchio token.
alter table api_tokens add column mfa_verified boolean not null default false;
