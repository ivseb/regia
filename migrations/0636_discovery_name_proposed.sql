-- Una Discovery comincia da un racconto o da qualche file: il nome, e il problema se nessuno l'ha scritto, li propone
-- Regia. title_by e goal_by dicono chi ha scritto il testo: «text» è un nome provvisorio preso dalle prime parole. Ciò che
-- ha scritto una persona non si tocca più. naming_since c'è finché si aspetta la proposta.
alter table discoveries add column title_by text not null default 'person' check (title_by in ('person', 'text', 'ai'));
alter table discoveries add column goal_by text not null default 'person' check (goal_by in ('person', 'ai'));
alter table discoveries add column naming_since timestamptz;
alter table discoveries add column naming_tries integer not null default 0;
alter table discoveries add column naming_lease timestamptz;
create index discoveries_naming on discoveries (naming_since) where naming_since is not null;

alter table discovery_uses drop constraint discovery_uses_kind_check;
alter table discovery_uses add constraint discovery_uses_kind_check check (kind in ('read', 'tidy', 'prepare', 'ask', 'code', 'picture', 'name'));
