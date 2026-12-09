-- Il modello di piano predefinito può essere un modello dell'organizzazione (0312), non solo uno dei quattro di
-- sistema: come per ext_project, la validazione sta nel codice (projects.ValidTemplate).
alter table project_settings drop constraint if exists project_settings_default_template_check;
alter table project_settings add constraint project_settings_default_template_format check (default_template ~ '^[a-z][a-z0-9_]{0,62}$');
