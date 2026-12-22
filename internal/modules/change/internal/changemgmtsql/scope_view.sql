-- name: ScopeVersions :many
with c as (
 select c.*,change_scope_snapshot(tenant_id,id,element_id) as current_scope from changes c where c.id=$1
 ), versions as (
 select 0 as n,false as legacy,now() as at,null::timestamptz as granted,'' as who,false as admin,'' as reason,current_scope as doc from c
 union all
 (select r.revision,r.legacy,r.submitted_at,r.granted_at,coalesce(m.display_name,''),coalesce(r.decision_ref='amministratore',false),coalesce(r.reason,''),r.snapshot
 from change_scope_revisions r left join members m on m.tenant_id=r.tenant_id and m.id=r.granted_by
 where r.change_id=$1 order by r.revision desc limit 20)
 )
 select c.scope_revision as current_revision,c.scope_review as review,md5(c.current_scope::text)::text as stamp,v.n as revision,v.legacy,v.at as submitted_at,v.granted as granted_at,v.who as by,v.admin,v.reason,
 coalesce((select jsonb_agg(jsonb_build_object('title',e.title,'application',coalesce(nullif(a.code,''),e.ref),'service',coalesce(s.name,''),
 'digest',coalesce(x->>'digest',''),'version',coalesce(x->>'version',''),'environment',coalesce(x->>'env',''),'origin',coalesce(x->>'origin',''))
 order by e.ref,s.name,x->>'env',x->>'version')
 from jsonb_array_elements_text(v.doc->'apps') app
 join elements e on e.tenant_id=c.tenant_id and e.id=app::uuid and e.deleted_at is null
 left join ext_application a on a.tenant_id=c.tenant_id and a.element_id=e.id
 left join lateral jsonb_array_elements(v.doc->'targets') x on x->>'app'=app
 left join services s on s.tenant_id=c.tenant_id and s.id=(x->>'svc')::uuid and s.application_element_id=e.id
 where e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)),'[]')::jsonb as targets
 from c cross join versions v order by v.n desc;
