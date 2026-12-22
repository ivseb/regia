-- name: ConfigProcessLabel :one
select name from process_definitions where key = @key::text;

-- name: ConfigReviewTemplateLabel :one
select name from questionnaire_templates where key = @key::text order by version desc limit 1;

-- name: ConfigReviewTypeLabel :one
select name from review_types where key = @key::text;

-- name: ConfigCatalogLabel :one
select name from requirement_catalogs where key = @key::text order by version desc limit 1;

-- name: ConfigApprovalPolicyLabel :one
select name from approval_policies where id::text = @key::text;

-- name: ConfigPortalEntryLabel :one
select coalesce(nullif(label, ''), key)::text from portal_entries where key = @key::text;

-- name: ConfigGovernanceBodyLabel :one
select name from governance_bodies where id::text = @key::text;

-- name: ConfigProcessObjects :many
select key, name from process_definitions where not archived order by lower(name);

-- name: ConfigReviewTemplateObjects :many
select key, name from (select distinct on (key) key, name from questionnaire_templates order by key, version desc) t order by lower(name);

-- name: ConfigReviewTypeObjects :many
select key, name from review_types where not archived order by lower(name);

-- name: ConfigCatalogObjects :many
select key, name from (select distinct on (key) key, name from requirement_catalogs order by key, version desc) t order by lower(name);

-- name: ConfigApprovalPolicyObjects :many
select id::text as key, name from approval_policies where active order by lower(name);

-- name: ConfigPortalEntryObjects :many
select key, coalesce(nullif(label, ''), key)::text as name from portal_entries order by lower(coalesce(nullif(label, ''), key));

-- name: ConfigGovernanceBodyObjects :many
select id::text as key, name from governance_bodies where not archived order by lower(name);
