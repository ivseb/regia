-- name: AbsencesOf :many
select a.id::text as id, a.member_id::text as member_id, m.display_name as member, to_char(a.from_date, 'YYYY-MM-DD') as "from", to_char(a.to_date, 'YYYY-MM-DD') as "to",
	a.kind, a.hours_per_day, a.note
from member_absences a join members m on m.tenant_id = a.tenant_id and m.id = a.member_id
where a.member_id::text = sqlc.arg(member_id)::text and a.to_date >= sqlc.arg(from_date)::date and a.from_date <= sqlc.arg(to_date)::date order by a.from_date;

-- name: ListAbsences :many
select a.id::text as id, a.member_id::text as member_id, m.display_name as member, to_char(a.from_date, 'YYYY-MM-DD') as "from", to_char(a.to_date, 'YYYY-MM-DD') as "to",
	a.kind, a.hours_per_day, a.note
from member_absences a join members m on m.tenant_id = a.tenant_id and m.id = a.member_id
where a.to_date >= sqlc.arg(from_date)::date and a.from_date <= sqlc.arg(to_date)::date
  and (sqlc.narg(member_id)::text is null or a.member_id::text = sqlc.narg(member_id)::text)
order by a.from_date, m.display_name limit 500;

-- name: AbsencesInPeriod :many
select a.id::text as id, a.member_id::text as member_id, ''::text as member, to_char(a.from_date, 'YYYY-MM-DD') as "from", to_char(a.to_date, 'YYYY-MM-DD') as "to",
	a.kind, a.hours_per_day, a.note
from member_absences a where a.to_date >= sqlc.arg(from_date)::date and a.from_date <= sqlc.arg(to_date)::date;

-- name: InsertAbsence :exec
insert into member_absences (tenant_id, id, member_id, from_date, to_date, kind, hours_per_day, note, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(member_id)::uuid, sqlc.arg(from_date)::date, sqlc.arg(to_date)::date, sqlc.arg(kind), sqlc.narg(hours_per_day), sqlc.narg(note), sqlc.narg(created_by)::uuid);

-- name: AbsenceByID :one
select a.id::text as id, a.member_id::text as member_id, m.display_name as member, to_char(a.from_date, 'YYYY-MM-DD') as "from", to_char(a.to_date, 'YYYY-MM-DD') as "to",
	a.kind, a.hours_per_day, a.note
from member_absences a join members m on m.tenant_id = a.tenant_id and m.id = a.member_id where a.id = $1;

-- name: AbsenceMember :one
select member_id::text from member_absences where id::text = $1;

-- name: DeleteAbsence :exec
delete from member_absences where id::text = $1;
