-- Il ruolo appartiene al repository. Cambiare ramo o consenso non deve
-- riattivare la pubblicazione delle versioni di una pipeline.
alter table connector_repositories
    add column repository_role text not null default 'application'
        check (repository_role in ('application','library','pipeline','infrastructure','documentation')),
    add column documentation_checks boolean not null default false,
    add constraint repository_documentation_checks check (repository_role = 'documentation' or not documentation_checks);

create index connector_support_services on connector_repositories (tenant_id, lower(service_name))
    where mapping_status = 'confirmed' and repository_role <> 'application';

-- Il nome del servizio è univoco fra le associazioni confermate. La vista
-- riclassifica anche lo storico senza cancellare rilasci, prove o vulnerabilità.
create view application_release_services with (security_invoker = true) as
    select s.* from services s where not exists (
        select from connector_repositories r
        where r.tenant_id = s.tenant_id and lower(r.service_name) = lower(s.name)
          and r.mapping_status = 'confirmed' and r.repository_role <> 'application'
    );

create view application_deployments_live with (security_invoker = true) as
    select d.* from deployments_live d where d.service_id is null or exists (
        select from application_release_services s
        where s.tenant_id = d.tenant_id and s.id = d.service_id
    );
