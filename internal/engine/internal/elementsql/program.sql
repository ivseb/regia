-- name: IsProgramUnit :one
select exists (select from org_units where id = @program_id::uuid and kind = 'program') as ok;

-- name: ListProgramPublicationItems :many
select p.element_id from program_publications p
 join live_programs() w on w.id = p.program_id
 join live_programs() v on v.id = @program_id::uuid
 where (@is_admin::boolean or v.id in (select program_id from program_duties(@member_id::uuid)))
 and (p.program_id = v.id or exists (select from program_participants x where x.element_id = p.element_id and x.program_id = v.id));

-- name: ListConditionCandidates :many
select e.id::text as id from elements e
    join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
    where (@type_key::text = '' or t.key = @type_key::text) and e.deleted_at is null and not e.is_draft and e.number is not null
    order by e.number desc limit @max_rows::int;
