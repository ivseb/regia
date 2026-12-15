-- Si conserva il riferimento, mai una copia del testo o di diritti di lettura.
create table kb_proof_points (
 tenant_id uuid not null, id uuid not null default gen_random_uuid(),
 page_id uuid not null, target_id uuid not null,
 revision int not null, target_stamp text not null,
 decision_id uuid, recorded_at timestamptz not null default clock_timestamp(),
 primary key (tenant_id,id),
 foreign key(tenant_id,page_id) references kb_pages(tenant_id,element_id) on delete cascade,
 foreign key(tenant_id,target_id) references elements(tenant_id,id) on delete cascade
);
select enable_tenant_rls('kb_proof_points');
create index kb_proof_by_target on kb_proof_points(tenant_id,target_id,page_id,recorded_at desc);

create function proof_target_stamp(t uuid, e uuid) returns text language sql stable as $$
 select md5(jsonb_build_array(a.title,a.body_text,q.verification_method,q.verification_check,q.verification_criterion,q.scope,q.impact_id)::text)
 from elements a left join ext_requirement q on q.tenant_id=a.tenant_id and q.element_id=a.id
 where a.tenant_id=t and a.id=e
$$;
create function kb_link_point() returns trigger language plpgsql as $$
begin
 if exists(select from relation_types rt where rt.tenant_id=new.tenant_id and rt.id=new.type_id and rt.key='documents') then
   insert into kb_proof_points(tenant_id,page_id,target_id,revision,target_stamp)
    select new.tenant_id,k.element_id,new.target_id,k.version,proof_target_stamp(new.tenant_id,new.target_id)
    from kb_pages k where k.tenant_id=new.tenant_id and k.element_id=new.source_id;
 end if;
 return new;
end $$;
create trigger kb_proof_on_link after insert on relations for each row execute function kb_link_point();

create function kb_decision_point() returns trigger language plpgsql as $$
begin
 if new.status in ('pending','cancelled') or (tg_op='UPDATE' and old.status=new.status) then return new; end if;
 insert into kb_proof_points(tenant_id,page_id,target_id,revision,target_stamp,decision_id)
 select r.tenant_id,r.source_id,r.target_id,coalesce(k.approved_version,k.version),proof_target_stamp(r.tenant_id,r.target_id),new.id
 from relations r join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='documents'
 join kb_pages k on k.tenant_id=r.tenant_id and k.element_id=r.source_id
 where r.tenant_id=new.tenant_id and r.target_id=new.element_id;
 return new;
end $$;
create trigger kb_proof_on_decision after insert or update of status on approval_requests for each row execute function kb_decision_point();
