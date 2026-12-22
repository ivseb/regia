-- name: GovernanceRules :one
select coalesce((select rules from responsibility_rules where tenant_id = app_tenant()), '{}'::jsonb)::jsonb as rules;
