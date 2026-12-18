-- L'AI di Discovery segue l'impostazione dell'organizzazione (Configurazione › AI): il modulo non ha più un
-- interruttore proprio. Il modulo stesso resta spento finché chi amministra non lo accende.
alter table discovery_config drop column ai;
