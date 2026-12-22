-- name: ReadEstimate :one
select estimate_high_cents, driver
from ext_demand
where element_id = $1;

-- name: SearchOrgUnits :many
select id, name, kind, code, parent_id
from org_units
where not archived and kind <> 'team'
  and (@term = '' or name ilike '%' || @term || '%' or code ilike '%' || @term || '%')
  and (cardinality(@ids::text[]) = 0 or id::text = any(@ids))
order by name, id
limit nullif(@max_rows, 0);

-- name: ElementRefVisible :one
select exists (
    select 1 from elements e
    where e.ref in ($1, upper($1)) and e.deleted_at is null and not e.is_draft
      and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
);
