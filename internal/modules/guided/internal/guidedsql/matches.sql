-- name: CatalogMatches :many
with active as (
  select e.id,e.ref,e.title from elements e
  join element_types et on et.id=e.type_id and et.tenant_id=e.tenant_id and et.key in ('application','capability')
  join spaces s on s.tenant_id=e.tenant_id and s.id=e.space_id
  left join options o on o.id=e.state_id
  where e.deleted_at is null and not e.is_draft and e.confidential_root_id is null
    and coalesce(s.settings->>'access','')<>'restricted' and coalesce(o.category,'') not in ('done','cancelled')
 ), edges as (
  select r.source_id,c.title from relations r join relation_types rt on rt.id=r.type_id and rt.tenant_id=r.tenant_id and rt.ea_category='capability' and not rt.archived
  join active c on c.id=r.target_id join ext_capability ec on ec.element_id=c.id
 ), supported as (
  select distinct i.application_id from ext_impact i join elements e on e.id=i.element_id
  join spaces s on s.id=e.space_id and s.tenant_id=e.tenant_id and coalesce(s.settings->>'access','')<>'restricted'
  where i.request_id=nullif(sqlc.arg(request)::text,'')::uuid and i.change_kind<>'none' and e.deleted_at is null and not e.is_draft and e.confidential_root_id is null
 ), scored as (
  select e.id,coalesce(nullif(a.code,''),e.ref) as code,e.ref,e.title,coalesce(c.title,'') as cap, s.application_id is not null as recorded,
   (case when s.application_id is not null then 100 else 0 end +
    case when length(a.code)>=3 and position(' '||lower(a.code)||' ' in sqlc.arg(haystack)::text)>0 then 8 else 0 end +
    (select count(*) from unnest(sqlc.arg(terms)::text[]) word where lower(e.title) like '%'||word||'%')*2+
    (select count(*) from unnest(sqlc.arg(terms)::text[]) word where lower(c.title) like '%'||word||'%')*3) as score
  from active e join ext_application a on a.element_id=e.id
  left join edges c on c.source_id=e.id left join supported s on s.application_id=e.id
 ), best as (
  select distinct on (ref) * from scored where score>=2 order by ref,score desc,cap
 ), direct as (
  select * from best order by score desc,ref limit 8
 ), affected as (
  select case when rt.impact_direction='forward' then r.source_id else r.target_id end as consumer,
   case when rt.impact_direction='forward' then r.target_id else r.source_id end as provider
  from relations r join relation_types rt on rt.id=r.type_id and rt.tenant_id=r.tenant_id
  where rt.ea_category='dependency' and rt.impact_direction<>'none' and not rt.archived
 ), neighbours as (
  select distinct on (a.element_id) e.title,coalesce(nullif(a.code,''),e.ref) as code,e.ref,coalesce(c.title,'') as cap,d.code as via
  from affected r join direct d on d.id=r.provider
  join active e on e.id=r.consumer join ext_application a on a.element_id=e.id
  left join edges c on c.source_id=e.id
  where not exists(select from direct dm where dm.id=e.id)
  order by a.element_id,d.score desc,d.code,c.title
 ), ranked as (
  select title,code,ref,cap,recorded,'' as via,score from direct
  union all
  select title,code,ref,cap,false,via,0 from neighbours
 )
 select title::text as app, code::text as code, ref as key, cap::text as capability, recorded::boolean as recorded, via::text as via from ranked order by score desc,ref limit 8;
