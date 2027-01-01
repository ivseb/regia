-- Le parti che una variazione chiede di togliere: restano nel piano finché chi firma non dice sì. Le variazioni già aperte
-- non ne hanno: le loro parti sono uscite quando sono state tolte.
alter table ext_change_request add column removals uuid[] not null default '{}';
