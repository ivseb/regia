-- Verifica di usabilità, G16: lo stesso dato in una forma sola, sulla richiesta.
--
-- 1. «Referente IT» era un campo personalizzato (persona) accanto al ruolo «Referente di business»:
--    diventa un ruolo sulla richiesta (it_contact), che si assegna e si cambia come gli altri in
--    «Persone e ruoli». Chi era nel campo diventa titolare del ruolo.
-- 2. «Data go-live richiesta» era un campo personalizzato (data) accanto alla «Data desiderata» dei
--    dati della domanda: resta solo quest'ultima, «Data desiderata di go-live». Il valore del campo
--    passa nella data desiderata dove questa è vuota.
-- I due campi (chiavi referente_it e data_golive, del pacchetto di esempio della demand) si archiviano
-- e si staccano dalla richiesta; i loro valori escono dalle richieste. Le organizzazioni senza quei
-- campi non cambiano, salvo il ruolo nuovo.

insert into stakeholder_roles (tenant_id, key, name)
select t.tenant_id, 'it_contact', 'Referente IT'
from element_types t
where t.key = 'business_request'
  and not exists (select 1 from stakeholder_roles r where r.tenant_id = t.tenant_id and r.key = 'it_contact');

insert into stakeholders (tenant_id, element_id, role_id, member_id)
select e.tenant_id, e.id, r.id, m.id
from elements e
join element_types ty on ty.tenant_id = e.tenant_id and ty.id = e.type_id and ty.key = 'business_request'
join field_defs f on f.tenant_id = e.tenant_id and f.key = 'referente_it' and f.data_type = 'member'
join stakeholder_roles r on r.tenant_id = e.tenant_id and r.key = 'it_contact'
cross join lateral jsonb_array_elements_text(
  case jsonb_typeof(e.fields -> 'referente_it') when 'array' then e.fields -> 'referente_it' else jsonb_build_array(e.fields -> 'referente_it') end
) as v(member_id)
join members m on m.tenant_id = e.tenant_id and m.id::text = v.member_id
where e.fields ? 'referente_it' and jsonb_typeof(e.fields -> 'referente_it') in ('string', 'array')
on conflict do nothing;

update ext_demand d
set desired_date = left(e.fields ->> 'data_golive', 10)::date
from elements e
join element_types ty on ty.tenant_id = e.tenant_id and ty.id = e.type_id and ty.key = 'business_request'
join field_defs f on f.tenant_id = e.tenant_id and f.key = 'data_golive' and f.data_type in ('date', 'datetime')
where d.tenant_id = e.tenant_id and d.element_id = e.id
  and d.desired_date is null
  and e.fields ->> 'data_golive' ~ '^\d{4}-\d{2}-\d{2}';

delete from element_values v
using field_defs f, elements e, element_types ty
where f.tenant_id = v.tenant_id and f.id = v.field_id
  and ((f.key = 'referente_it' and f.data_type = 'member') or (f.key = 'data_golive' and f.data_type in ('date', 'datetime')))
  and e.tenant_id = v.tenant_id and e.id = v.element_id
  and ty.tenant_id = e.tenant_id and ty.id = e.type_id and ty.key = 'business_request';

update elements e
set fields = e.fields - 'referente_it' - 'data_golive'
from element_types ty
where ty.tenant_id = e.tenant_id and ty.id = e.type_id and ty.key = 'business_request'
  and (e.fields ? 'referente_it' or e.fields ? 'data_golive')
  and exists (select 1 from field_defs f where f.tenant_id = e.tenant_id
              and ((f.key = 'referente_it' and f.data_type = 'member') or (f.key = 'data_golive' and f.data_type in ('date', 'datetime'))));

delete from type_fields tf
using field_defs f, element_types ty
where f.tenant_id = tf.tenant_id and f.id = tf.field_id
  and ((f.key = 'referente_it' and f.data_type = 'member') or (f.key = 'data_golive' and f.data_type in ('date', 'datetime')))
  and ty.tenant_id = tf.tenant_id and ty.id = tf.type_id and ty.key = 'business_request';

update field_defs f
set archived = true, updated_at = now()
where ((f.key = 'referente_it' and f.data_type = 'member') or (f.key = 'data_golive' and f.data_type in ('date', 'datetime')))
  and not exists (select 1 from type_fields tf where tf.tenant_id = f.tenant_id and tf.field_id = f.id);
