-- name: FieldKeysOfSets :many
select option_set_id::uuid as option_set_id, key from field_defs where option_set_id = any(@set_ids::uuid[]) order by key;

-- name: OptionSetKind :one
select kind from option_sets where id::text = @id::text;

-- name: InsertOptionSet :exec
insert into option_sets (tenant_id, id, name, kind) values (app_tenant(), @id::uuid, @name::text, @kind::text);

-- name: InsertOption :exec
insert into options (tenant_id, id, option_set_id, name, color, ordinal, archived, labels)
values (app_tenant(), @id::uuid, @option_set_id::uuid, @name::text, nullif(@color::text, ''), @ordinal::int, @archived::boolean, @labels::jsonb);

-- name: DeleteUnusedOptionSet :exec
delete from option_sets os where os.id = @id::uuid and os.kind <> 'state'
    and not exists (select 1 from field_defs where option_set_id = os.id)
    and not exists (select 1 from element_types where state_set_id = os.id);

-- name: LockOptionIDsOfSet :many
select id from options where option_set_id = @option_set_id::uuid for update;

-- name: OptionUsage :one
select name, (exists (select 1 from element_values where v_ref = @id::uuid)
    or exists (select 1 from elements where state_id = @id::uuid))::boolean as used from options where id = @id::uuid;

-- name: ArchiveOption :exec
update options set archived = true, ordinal = 100000 where id = @id::uuid;

-- name: DeleteOption :exec
delete from options where id = @id::uuid;

-- name: ClearOptionNames :exec
update options set name = id::text where id = any(@ids::uuid[]);

-- name: UpdateOption :exec
update options set name = @name::text, color = nullif(@color::text, ''), ordinal = @ordinal::int, archived = @archived::boolean, labels = @labels::jsonb
where id = @id::uuid;

-- name: MergeOptionByName :execrows
update options set color = nullif(@color::text, ''), ordinal = @ordinal::int, archived = @archived::boolean, labels = labels || @labels::jsonb
where option_set_id = @option_set_id::uuid and lower(name) = lower(@name::text);

-- name: CatalogOptionSets :many
select os.id, os.name, os.kind, count(f.id)::int as fields from option_sets os
join field_defs f on f.tenant_id = os.tenant_id and f.option_set_id = os.id
where os.kind in ('enum', 'version') group by os.id, os.name, os.kind order by lower(os.name);

-- name: OptionIDsInOrder :many
-- Le voci di un elenco nell'ordine in cui si leggono, per ordinare le liste.
select id::text from options where option_set_id = @option_set_id::uuid order by ordinal, lower(name), id;

-- name: StateIDsInOrder :many
-- Le fasi nell'ordine del processo; elenchi vuoti non filtrano.
select o.id::text from options o
join option_sets os on os.tenant_id = o.tenant_id and os.id = o.option_set_id
where os.kind = 'state'
  and (coalesce(cardinality(@types::uuid[]), 0) = 0 or o.option_set_id in (select state_set_id from element_types where id = any(@types::uuid[])))
  and (coalesce(cardinality(@states::uuid[]), 0) = 0 or o.id = any(@states::uuid[]))
  and coalesce(o.category, 'todo') = any(@categories::text[])
order by o.ordinal, lower(o.name), o.id;
