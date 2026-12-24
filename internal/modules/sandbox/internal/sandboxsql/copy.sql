-- name: BindTenant :exec
select set_config('app.tenant_id', sqlc.arg(tenant_id)::text, true);

-- name: ListMemberIDs :many
select id::text as id from members;

-- name: GetAllMembersGroupID :one
select id::text as id from groups where system_kind = 'all_members';

-- name: UpdateSharedRoles :exec
update roles r set capabilities = x.capabilities, scopes = x.scopes
from jsonb_to_recordset(sqlc.arg(rows)::jsonb) as x(key text, capabilities jsonb, scopes text[]) where r.key = x.key;

-- name: ReadSample :one
select coalesce(jsonb_agg(
  to_jsonb(e) || jsonb_build_object(
    'number', n, 'title', tname || ' di prova ' || n, 'body', null, 'body_text', '', 'fields', '{}'::jsonb,
    'assignee_id', null, 'reporter_id', null, 'parent_id', null, 'created_by', null, 'updated_by', null,
    'process_version_id', null, 'visibility_limited', false, 'search', null, 'version', 1, 'ref', null)
), '[]'::jsonb)::jsonb as rows
from (
  select x.*, row_number() over (partition by x.space_id order by x.created_at, x.id) n
  from (
    select e.*, t.name tname, row_number() over (partition by e.type_id order by e.created_at desc, e.id) rk
    from elements e join element_types t on t.id = e.type_id
    where not e.is_draft and e.deleted_at is null and t.extension is null and e.state_id is not null
  ) x where x.rk <= sqlc.arg(sample_limit)::int
) e;

-- name: ResetSpaceCounters :exec
update spaces s set
  next_number = coalesce((select max(number) from elements e where e.space_id = s.id and e.number < sqlc.arg(aux_base)::bigint), 0) + 1,
  next_aux_number = coalesce((select max(number) - sqlc.arg(aux_base)::bigint from elements e where e.space_id = s.id and e.number >= sqlc.arg(aux_base)::bigint), 0) + 1;

-- name: DeleteAllElements :exec
delete from elements;

-- name: DeleteElementRefCounters :exec
delete from element_ref_counters;

-- name: ClearScorecardTypeStates :exec
update element_types set state_set_id = null
where id in (select type_id from scorecards where status <> 'draft');

-- name: HasScorecardConflict :one
with local_cards as (select * from scorecards for update)
select exists (
  select from local_cards s where s.status <> 'draft' and not exists (
    select from jsonb_populate_recordset(null::scorecards, sqlc.arg(main_rows)::jsonb) m
    where m.id = s.id and (m.status = s.status or m.status = 'superseded')
    and (m.key,m.version,m.name,m.method,m.criteria,m.scorer_roles,m.description,m.type_id)
    is not distinct from (s.key,s.version,s.name,s.method,s.criteria,s.scorer_roles,s.description,s.type_id)
  )
)::bool as conflict;

-- name: SupersedeScorecards :exec
update scorecards s set status = 'superseded'
from jsonb_populate_recordset(null::scorecards, sqlc.arg(main_rows)::jsonb) m
where s.id = m.id and s.status = 'published' and m.status = 'superseded';

-- name: ListKeptRows :many
select 'role'::text as kind, key::text as key, id::text as id from roles where key is not null
union all select 'type', key, id::text from element_types
union all select 'company', 'company', id::text from org_units where kind = 'company' and parent_id is null;

-- name: SupersedeReplacedScorecards :exec
update scorecards s set status = 'superseded'
from jsonb_populate_recordset(null::scorecards, sqlc.arg(rows)::jsonb) m
where s.status = 'published' and m.key = s.key
  and (m.name,m.method,m.criteria,m.scorer_roles,m.description,m.type_id)
  is distinct from (s.name,s.method,s.criteria,s.scorer_roles,s.description,s.type_id);

-- name: InsertMissingScorecards :exec
insert into scorecards (tenant_id, id, name, method, criteria, active, key, version, status, description, type_id, scorer_roles, notes,
  created_by, created_at, published_by, published_at)
select m.tenant_id, m.id, m.name, m.method, m.criteria, m.active, m.key,
  coalesce((select max(x.version) from scorecards x where x.key = m.key), 0) + 1,
  m.status, m.description, m.type_id, m.scorer_roles, m.notes, m.created_by, m.created_at, m.published_by, m.published_at
from jsonb_populate_recordset(null::scorecards, sqlc.arg(rows)::jsonb) m
where not exists (select from scorecards s where s.key = m.key and s.status = 'published');
