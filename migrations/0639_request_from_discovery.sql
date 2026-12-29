-- La richiesta che nasce da una Discovery arriva con i campi già compilati. Quale parte del documento finisce in quale campo
-- lo dice il campo stesso (settings.from_discovery), così ogni organizzazione lo cambia dalla configurazione. Qui prendono
-- un valore di partenza i campi di testo con cui nasce il tipo «richiesta», se nessuno l'ha già scelto.
update field_defs f set settings = f.settings || jsonb_build_object('from_discovery', m.pieces)
from (values
    ('obiettivi', '["asked"]'::jsonb),
    ('requisiti_business', '["inside"]'::jsonb),
    ('benefici_attesi', '["goals"]'::jsonb),
    ('perimetro_vincoli', '["outside", "apps", "areas", "settled", "times", "later"]'::jsonb)
) as m(key, pieces)
where f.key = m.key and f.data_type = 'text' and not f.settings ? 'from_discovery'
  and exists (select 1 from type_fields tf join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id
              where tf.tenant_id = f.tenant_id and tf.field_id = f.id and t.key = 'business_request');

-- I campi che la pubblicazione ha scritto: l'impronta li comprende, così si riconosce una richiesta corretta a mano anche lì.
alter table discovery_publications add column fields text[] not null default '{}';
