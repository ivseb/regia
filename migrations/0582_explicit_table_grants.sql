-- I privilegi predefiniti di PostgreSQL non distinguono le partizioni dalle
-- tabelle ordinarie. I nuovi oggetti vanno autorizzati dopo aver attivato la RLS.
alter default privileges in schema public
    revoke all privileges on tables from mytrack_app;
