-- Un prodotto di terze parti, più installazioni: l'applicazione riunita in un'altra (devsecops/products.go)
-- ricorda in quale è confluita. I suoi servizi sono passati là; se uno le viene riassociato, torna in esercizio.
alter table ext_application add column joined_into uuid;
alter table ext_application add constraint ext_application_joined_fk
  foreign key (tenant_id, joined_into) references elements (tenant_id, id) on delete set null (joined_into);
create index on ext_application (tenant_id, joined_into) where joined_into is not null;
