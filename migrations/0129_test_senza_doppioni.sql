-- Gestione dei test: con lo strumento dei test «entrambi» lo stesso test non conta due volte
-- (docs/sviluppo/test-management.md).
--
-- Un test set o un difetto di ALM che è stato migrato (origin «import», 0128) e che il
-- connettore continua a leggere (origin «alm») esiste in due copie. Conta solo la copia
-- migrata: la lettura del connettore si ignora per certificazione, gate ed evidenze.
-- Chiavi: connettore «<integrazione>/<dominio>/<progetto>/set/<id>» e «…/defect/<id>»;
-- migrazione «alm:<integrazione>/<dominio>/<progetto>/test-sets/<id>» e «…/defects/<id>».

create or replace function test_set_superseded(p_origin text, p_key text) returns boolean language sql stable as $$
  select p_origin = 'alm' and exists (select 1 from test_sets i where i.origin = 'import'
    and i.source_key = 'alm:' || regexp_replace(p_key, '/set/([^/]+)$', '/test-sets/\1'))
$$;

create or replace function test_defect_superseded(p_origin text, p_key text) returns boolean language sql stable as $$
  select p_origin = 'alm' and exists (select 1 from test_defects i where i.origin = 'import'
    and i.source_key = 'alm:' || regexp_replace(p_key, '/defect/([^/]+)$', '/defects/\1'))
$$;
