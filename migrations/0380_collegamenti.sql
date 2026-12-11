-- Collegamenti dalla scheda: i tre tipi base («collegato a», «blocca», «duplica») esistevano solo
-- dopo un import. Ora ci sono in ogni organizzazione, come li crea l'import.
insert into relation_types (tenant_id, id, key, outward_name, inward_name, directed, is_system)
select t.id, gen_random_uuid(), v.key, v.outward, v.inward, v.directed, false
from tenants t
cross join (values
  ('blocks', 'blocca', 'è bloccato da', true),
  ('relates', 'collegato a', 'collegato a', false),
  ('duplicates', 'duplica', 'è duplicato da', true)
) as v(key, outward, inward, directed)
on conflict do nothing;
