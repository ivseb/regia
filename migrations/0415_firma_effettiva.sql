-- Il titolare dell'incarico resta member_id. La separazione fra passi riguarda
-- la persona che ha deciso, anche quando rappresentava un altro titolare.
-- Sulle firme storiche non si attribuiscono retroattivamente nuove identità.
alter table approval_step_signatures add column signed_by uuid;
alter table approval_step_signatures add foreign key (tenant_id,signed_by)
    references members(tenant_id,id) on delete set null (signed_by);
