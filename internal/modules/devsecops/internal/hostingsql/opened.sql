-- name: TakeOpened :many
-- Le installazioni che un rilascio ha appena detto aperte a Internet, segnate come dette. waiting: a Regia risulta altro
-- e deve decidere una persona. Se ha già deciso di tenere ciò che c'era, o l'installazione non si guarda più, si tace.
with taken as (
  update installations i set opened_at = null where i.opened_at is not null
  returning i.tenant_id, i.service_id, i.environment_id, i.exposure, i.declared_kept, i.retired_at
)
select s.application_element_id::text as application_id, e.name as environment, bool_and(t.exposure <> 'internet')::boolean as waiting
from taken t
join services s on s.tenant_id = t.tenant_id and s.id = t.service_id and s.archived_at is null
join environments e on e.tenant_id = t.tenant_id and e.id = t.environment_id and not e.ignored and not e.temporary
join ext_application a on a.tenant_id = t.tenant_id and a.element_id = s.application_element_id and coalesce(a.lifecycle, '') <> 'retired' and a.joined_into is null
where t.retired_at is null and (t.exposure = 'internet' or not t.declared_kept)
group by s.application_element_id, e.name, e.is_production
order by 1, e.is_production desc, e.name;
