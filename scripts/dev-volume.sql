-- Riservato al server e2e temporaneo. PostgreSQL verifica il percorso.
\set ON_ERROR_STOP on
do $$
begin
 if current_setting('data_directory') !~ '/regia-scala\.[a-zA-Z0-9]+/data/pg' or current_setting('fsync') <> 'off' or inet_server_addr() is not null then
   raise exception 'Solo su un database temporaneo di collaudo';
 end if;
end $$;
begin;
select id as tid from tenants where slug='demo' and name='Demo S.p.A.' \gset
set local app.tenant_id = :'tid';
update tenants set name='Assicurazioni Scala · Collaudo' where id=:'tid';
insert into members(tenant_id,display_name,email)
select :'tid','Referente rete '||i,'scala'||i||'@esempio.test' from generate_series(1,3000)i;
create temporary table campione as
select kind, id, n, p||'-'||(100000+n) as ref, title||' · '||(array['Agenzie','Prestazioni','Contabilità','Back office','Intermediari','Rete digitale'])[1+n%6]||' '||n as titolo, off+n as numero
from (values
('application','ARC','Servizio polizze',500,100000),
('capability','CAP','Attività di rete',800,200000),
('change','CHG','Adeguamento premio',30000,300000),
('project','PRJ','Revisione del contratto',1500,400000),
('business_request','DEM','Rinnovo automatico',20000,500000),
('story','INT','Aggiornare i dati',150000,600000),
('page','DOC','Procedura di gestione',50000,900000)
) v(kind,p,title,num,off), lateral generate_series(1,num)n, lateral (select gen_random_uuid() id where n>0) z;
create unique index on campione (kind,n);
analyze campione;
create temporary table modelli as
select distinct on (t.key) t.key,e.type_id,e.space_id,e.state_id,e.created_by,e.process_version_id,o.category
from elements e join element_types t on t.id=e.type_id and t.tenant_id=e.tenant_id left join options o on o.id=e.state_id
where e.tenant_id=:'tid' and not e.is_draft and e.deleted_at is null
order by t.key,(o.category='done') desc nulls last,e.created_at,e.id;
insert into elements(tenant_id,id,space_id,type_id,number,ref,title,state_id,created_by,process_version_id,created_at,updated_at,resolved_at)
select :'tid',c.id,m.space_id,m.type_id,numero,ref,titolo,m.state_id,m.created_by,m.process_version_id,now()-n*interval '10 minutes',now()-n*interval '10 minutes',case when m.category in ('done','cancelled') then now()-n*interval '10 minutes' end
from campione c join modelli m on m.key=kind;
insert into ext_application(tenant_id,element_id,code) select :'tid',id,'SC-'||n from campione where kind='application';
insert into ext_capability(tenant_id,element_id,code) select :'tid',id,'FUN-'||n from campione where kind='capability';
insert into ext_project(tenant_id,element_id) select :'tid',id from campione where kind='project';
insert into kb_pages(tenant_id,element_id) select :'tid',id from campione where kind='page';
insert into relations(tenant_id,type_id,source_id,target_id)
select :'tid',t.id,a.id,b.id from generate_series(0,9999)i join campione a on a.kind='application' and a.n=i%500+1
join campione b on b.kind=case when i<2000 then 'capability' else 'application' end and b.n=case when i<2000 then 1+i%800 else 1+(i%500+i/500)%500 end
join relation_types t on t.tenant_id=:'tid' and t.key=case when i<2000 then 'supports' else 'calls_api' end;
insert into changes(tenant_id,id,number,title,kind,element_id,created_at,updated_at)
select :'tid',id,ref,titolo,'change',id,now()-n*interval '1 hour',now()-n*interval '1 hour' from campione where kind='change';
create temporary table svc as select i,gen_random_uuid() id,a.id as app from generate_series(1,3000)i join campione a on a.kind='application' and a.n=1+(i-1)%500;
insert into services(tenant_id,id,name,application_element_id,mapping_source)
select :'tid',id,'premi-rete-'||i,app,'manual' from svc;
insert into release_plans(tenant_id,version,application_id,environment,planned_for,change_id)
select :'tid','piano-'||s.i,s.app,'prod',current_date+s.i%90,c.id from svc s join campione c on c.kind='change' and c.n=s.i where s.i<=500;
insert into releases(tenant_id,service_id,version,change_id,change_number,released_at,payload_sha256)
select :'tid',s.id,'storico-'||c.n,c.id,c.ref,now()-c.n*interval '2 hours',md5(c.ref)||md5(c.ref) from campione c join svc s on s.i=1+(c.n-1)%3000 where c.kind='change' and c.n between 501 and 5000;
insert into findings(tenant_id,fingerprint,source,cve,severity,application_element_id,service_id,package,installed_version)
select :'tid','scala-'||n,'collaudo','CVE-2099-'||(10000+n%9000),(array['medium','high','low','critical'])[1+n%4],s.app,s.id,'pacchetto-'||n,'1.0' from generate_series(1,100000)n join svc s on s.i=1+n%3000;
-- Stessa consegna, molte decisioni con lo stesso istante. Il riepilogo
-- deve caricare solo quella valida, mantenendo consultabile l'intero storico.
insert into gate_decisions(tenant_id,application_element_id,service_id,environment,version,outcome,raw_outcome,mode,digest,created_at)
select :'tid',s.app,s.id,'prod','2.8.4','fail','fail','block','volume-'||seq.n,
  case when seq.n=254 then now() else now()-interval '1 day' end
from svc s cross join generate_series(1,254) seq(n) where s.i=1;
commit;
analyze;
