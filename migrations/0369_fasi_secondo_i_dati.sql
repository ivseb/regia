-- Fasi del modello di piano che servono solo ad alcuni progetti (docs/sviluppo/progetti.md): nel modello una fase può
-- avere la condizione «when» (per esempio dimensione_progetto: Grande). Qui il progetto ricorda quali fasi del suo
-- modello sono fuori dal piano per quella condizione: solo quelle rientrano quando il dato cambia, mai una fase che
-- qualcuno ha tolto o rinominato a mano.
alter table ext_project add column skipped_phases text[] not null default '{}';
