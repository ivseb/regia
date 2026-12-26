-- name: LandscapeApplications :many
-- Ciò che la mappa scrive di ogni applicazione oltre al nodo del grafo. L'esposizione è la più aperta tra le
-- installazioni attive, come la mandano le pipeline: qui non si chiede di nuovo.
select e.id::text as id, left(btrim(e.body_text), 400)::text as summary, coalesce(a.data_classification, '')::text as data_classification,
  a.origin::text as origin, (a.joined_into is not null)::boolean as joined, coalesce(m.display_name, '')::text as team_lead,
  coalesce((select i.exposure from installations i join services s on s.tenant_id = i.tenant_id and s.id = i.service_id
    where s.application_element_id = e.id and i.retired_at is null and i.exposure <> ''
    order by array_position(array['internet', 'restricted', 'internal', 'isolated'], i.exposure) limit 1), '')::text as exposure
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
left join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id
where e.id = any(sqlc.arg(ids)::uuid[]);

-- name: LandscapeTechnologies :many
select at.application_id::text as application_id, tc.name, tc.version, tc.category, coalesce(to_char(coalesce(tc.end_of_support, tc.end_of_life), 'YYYY-MM-DD'), '')::text as ends
from application_technologies at join technologies tc on tc.tenant_id = at.tenant_id and tc.id = at.technology_id
where at.application_id = any(sqlc.arg(ids)::uuid[]) order by lower(tc.name), tc.version;

-- name: LandscapeOwners :many
-- I ruoli attivi su applicazioni e asset logici. Il titolare può essere una persona, un gruppo o un'unità.
select sh.element_id::text as element_id, r.key, r.name as role, coalesce(m.display_name, g.name, u.name, '')::text as holder
from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
left join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.holder_unit_id
where sh.element_id = any(sqlc.arg(ids)::uuid[]) and assignment_active(sh.valid_from, sh.expires_at)
order by (r.key = 'application_owner') desc, r.name, 4;
