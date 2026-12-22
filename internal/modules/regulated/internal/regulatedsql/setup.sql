-- name: InterventionFieldExists :one
select exists (select 1 from field_defs where key = 'tipo_intervento')::boolean as found;

-- name: FieldKeyExists :one
select exists (select 1 from field_defs where key = sqlc.arg(key)::text)::boolean as found;

-- name: CriticalityLabelsExist :one
select exists (select 1 from criticality_labels)::boolean as found;

-- name: CatalogKeyExists :one
select exists (select 1 from requirement_catalogs where key = sqlc.arg(key)::text)::boolean as found;

-- name: UnitCodeExists :one
select exists (select 1 from org_units where code = sqlc.arg(code)::text)::boolean as found;

-- name: TemplateKeyExists :one
select exists (select 1 from questionnaire_templates where key = sqlc.arg(key)::text)::boolean as found;

-- name: ReviewTypeKeyExists :one
select exists (select 1 from review_types where key = sqlc.arg(key)::text)::boolean as found;

-- name: PlanTemplateKeyExists :one
select exists (select 1 from plan_templates where key = sqlc.arg(key)::text)::boolean as found;

-- name: ProcessKeyExists :one
select exists (select 1 from process_definitions where key = sqlc.arg(key)::text)::boolean as found;

-- name: VulnPolicyExists :one
select exists (select 1 from vuln_policy)::boolean as found;

-- name: GatePolicyExists :one
select exists (select 1 from gate_policies where environment = sqlc.arg(environment)::text)::boolean as found;

-- name: TestExitDefaultsSet :one
select exists (select 1 from testing_settings where exit_defaults <> '{}'::jsonb)::boolean as found;

-- name: SectestCadenceExists :one
select exists (select 1 from sectest_cadence)::boolean as found;

-- name: WaiverClassKeyExists :one
select exists (select 1 from waiver_classes where key = sqlc.arg(key)::text)::boolean as found;

-- name: RenameInterventionOption :execrows
update options o set name = sqlc.arg(new_name)::text from field_defs f
where f.key = 'tipo_intervento' and o.option_set_id = f.option_set_id and o.name = sqlc.arg(old_name)::text
  and not exists (select 1 from options x where x.option_set_id = f.option_set_id and lower(x.name) = lower(sqlc.arg(new_name)::text));

-- name: InsertCriticalityLabel :exec
insert into criticality_labels (tenant_id, system_value, label, ordinal) values (app_tenant(), sqlc.arg(system_value)::text, sqlc.arg(label)::text, sqlc.arg(ordinal)::int)
on conflict (tenant_id, system_value) do nothing;

-- name: DesignAuthority :one
select id::text as id, name from governance_bodies where kind = 'architecture_board' and bookable and not archived
order by id limit 1;

-- name: DocumentsReviewPolicy :one
select p.id::text as id, p.version, p.rules from approval_policies p
join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where t.key = 'page' and lower(p.stage) = lower('In revisione') limit 1;
