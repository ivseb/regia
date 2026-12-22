-- name: ConfigApprovers :many
select m.id::text from members m
where m.status = 'active' and m.member_type not in ('requester', 'service')
  and (exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
               where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && @perms::text[]
                 and assignment_active(ra.valid_from, ra.expires_at)
                 and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))
    or config_holds(m.id, @area::text, @object_kind::text, @key::text));

-- name: SensitiveKinds :one
select kinds from config_sensitive_settings;

-- name: SaveSensitiveKinds :exec
insert into config_sensitive_settings (tenant_id, kinds, updated_by, updated_at) values (app_tenant(), @kinds::text[], sqlc.narg(updated_by)::uuid, now())
on conflict (tenant_id) do update set kinds = excluded.kinds, updated_by = excluded.updated_by, updated_at = now();

-- name: PendingProposalPayload :one
select payload from config_proposals where sensitive_kind = @sensitive_kind::text and key = @key::text and status = 'pending'
order by proposed_at desc limit 1;

-- name: SupersedePendingProposals :many
update config_proposals set status = 'superseded', decided_at = now(), decision_note = 'Sostituita da una proposta più recente'
where sensitive_kind = @sensitive_kind::text and key = @key::text and status = 'pending' returning id::text;

-- name: InsertProposal :exec
insert into config_proposals (tenant_id, id, sensitive_kind, area, kind, key, title, payload, base, before, changes, proposed_by)
values (app_tenant(), @id::uuid, @sensitive_kind::text, @area::text, @kind::text, @key::text, @title::text, @payload::jsonb, @base::text,
        @before::jsonb, @changes::jsonb, sqlc.narg(proposed_by)::uuid);

-- name: MemberNameByID :one
select display_name from members where id = @id::uuid;

-- name: ListProposals :many
select p.id::text as id, p.sensitive_kind, p.area, p.kind, p.key, p.title, p.status, pm.display_name as proposed_by, p.proposed_by as proposed_by_id,
    p.proposed_at, dm.display_name as decided_by, p.decided_at, p.decision_note, p.changes, p.before, p.payload, p.base
from config_proposals p
left join members pm on pm.tenant_id = p.tenant_id and pm.id = p.proposed_by
left join members dm on dm.tenant_id = p.tenant_id and dm.id = p.decided_by
where (@status::text = 'all' or p.status = @status::text) and (@kind::text = '' or p.sensitive_kind = @kind::text) and (@key::text = '' or p.key = @key::text)
order by p.proposed_at desc limit 500;

-- name: ProposalByID :one
select p.id::text as id, p.sensitive_kind, p.area, p.kind, p.key, p.title, p.status, pm.display_name as proposed_by, p.proposed_by as proposed_by_id,
    p.proposed_at, dm.display_name as decided_by, p.decided_at, p.decision_note, p.changes, p.before, p.payload, p.base
from config_proposals p
left join members pm on pm.tenant_id = p.tenant_id and pm.id = p.proposed_by
left join members dm on dm.tenant_id = p.tenant_id and dm.id = p.decided_by
where p.id = @id::uuid;

-- name: ProposalByIDForUpdate :one
select p.id::text as id, p.sensitive_kind, p.area, p.kind, p.key, p.title, p.status, pm.display_name as proposed_by, p.proposed_by as proposed_by_id,
    p.proposed_at, dm.display_name as decided_by, p.decided_at, p.decision_note, p.changes, p.before, p.payload, p.base
from config_proposals p
left join members pm on pm.tenant_id = p.tenant_id and pm.id = p.proposed_by
left join members dm on dm.tenant_id = p.tenant_id and dm.id = p.decided_by
where p.id = @id::uuid for update of p;

-- name: DecideProposal :exec
update config_proposals set status = @status::text, decided_by = sqlc.narg(decided_by)::uuid, decided_at = now(), decision_note = sqlc.narg(note)::text
where id = @id::uuid;
