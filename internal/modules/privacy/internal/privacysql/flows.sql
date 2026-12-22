-- name: CatalogApplications :many
-- Le applicazioni del catalogo visibili, con ciò che dichiarano sui dati.
select e.id::text as id, coalesce(e.ref, '') as ref, e.title, coalesce(a.data_classification, '') as classification
from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id;

-- name: LinkedApplications :many
-- Le applicazioni collegate ad almeno un trattamento attivo.
select distinct ta.application_id::text from privacy_treatment_apps ta
join privacy_treatments t on t.tenant_id = ta.tenant_id and t.id = ta.treatment_id and t.status = 'active';

-- name: ApplicationDependencies :many
-- Le dipendenze fra applicazioni: relazioni del grafo con entrambi gli estremi applicazioni.
select r.id::text as id, rt.key as type, rt.outward_name as name, r.source_id::text as source, r.target_id::text as target, coalesce(r.attrs->>'data', '')::text as data
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.ea_category is not null
join ext_application sa on sa.tenant_id = r.tenant_id and sa.element_id = r.source_id
join ext_application ta on ta.tenant_id = r.tenant_id and ta.element_id = r.target_id
order by r.id;
