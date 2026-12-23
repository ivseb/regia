-- Una fase rinominata o tolta è citata per nome in altre tabelle. La mappa ha per chiave il nome di prima in minuscolo:
-- ogni riga si legge una volta sola, così anche due fasi che si scambiano il nome finiscono al posto giusto.

-- name: PhaseUsedElsewhere :many
select distinct lower(p->>'name')::text as phase from process_versions v
join process_definitions d on d.tenant_id = v.tenant_id and d.id = v.process_id
cross join jsonb_array_elements(v.definition->'phases') p
where d.type_id = @type_id::uuid and d.id <> @process_id::uuid and not d.archived and v.status = 'published';

-- name: RemapTypeFields :exec
update type_fields set required_from = coalesce(@phases::jsonb ->> lower(required_from), required_from),
    editable_until = coalesce(@phases::jsonb ->> lower(editable_until), editable_until)
where type_id = @type_id::uuid and (@phases::jsonb ? lower(required_from) or @phases::jsonb ? lower(editable_until));

-- name: RemapDataLocks :exec
update type_data_locks set editable_until = @phases::jsonb ->> lower(editable_until)
where type_id = @type_id::uuid and @phases::jsonb ? lower(editable_until);

-- name: RemapPolicyStages :exec
update approval_policies p set stage = @phases::jsonb ->> lower(p.stage)
where p.type_id = @type_id::uuid and @phases::jsonb ? lower(p.stage)
  and not exists (select 1 from approval_policies o where o.type_id = p.type_id and o.id <> p.id
      and lower(o.stage) = lower(@phases::jsonb ->> lower(p.stage)));

-- name: RemapPolicyOutcomes :exec
update approval_policies p set rules = jsonb_set(p.rules, '{outcomes}', (select jsonb_object_agg(o.key,
    coalesce(@phases::jsonb ->> lower(o.value), o.value)) from jsonb_each_text(p.rules->'outcomes') o))
where p.type_id = @type_id::uuid and exists (select 1 from jsonb_each_text(p.rules->'outcomes') o where @phases::jsonb ? lower(o.value));

-- name: RemapPendingApprovals :exec
update approval_requests r set stage = @phases::jsonb ->> lower(r.stage) from elements e
where e.tenant_id = r.tenant_id and e.id = r.element_id and e.type_id = @type_id::uuid and r.status = 'pending' and @phases::jsonb ? lower(r.stage);

-- name: RemapNotices :exec
update org_notification_rules set stage = @phases::jsonb ->> lower(stage)
where process_id = @process_id::uuid and @phases::jsonb ? lower(stage);

-- name: RemapGuides :exec
update process_guides set phase = @phases::jsonb ->> lower(phase)
where process_id = @process_id::uuid and @phases::jsonb ? lower(phase);

-- name: RemapLinksFrom :exec
update element_links set from_phase = @phases::jsonb ->> lower(from_phase)
where key = any(@keys::text[]) and @phases::jsonb ? lower(from_phase);

-- name: RemapLinksTo :exec
update element_links set to_phase = @phases::jsonb ->> lower(to_phase)
where key = any(@keys::text[]) and @phases::jsonb ? lower(to_phase);

-- name: ProcessesCitingPhase :many
select distinct d.name from process_versions v
join process_definitions d on d.tenant_id = v.tenant_id and d.id = v.process_id
cross join lateral jsonb_array_elements(coalesce(v.definition->'rules', '[]'::jsonb)) r
where d.id <> @process_id::uuid and not d.archived and v.status = 'published'
  and (lower(r->>'on') = any(@events::text[]) or exists (select 1 from jsonb_array_elements(coalesce(r->'actions', '[]'::jsonb)) a
      where a->>'kind' = 'set_linked_phase' and lower(a->'params'->>'phase') = any(@phases::text[])))
order by d.name;

-- name: DraftChanges :one
select changes from process_versions where id = @id::uuid;

-- name: SetDraftChanges :exec
update process_versions set changes = @changes::jsonb where process_id = @process_id::uuid and status = 'draft';

-- name: ConditionalFields :many
select id::text as id, visible_when from type_fields where type_id = @type_id::uuid and visible_when ~* '(state|stato|fase)\s*:';

-- name: SetVisibleWhen :exec
update type_fields set visible_when = @visible_when where id = @id::uuid;
