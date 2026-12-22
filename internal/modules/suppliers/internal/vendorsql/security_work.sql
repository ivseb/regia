-- Il vincolo applicativo («persona attiva» e «cambiamento collegato») è ripetuto in ogni query perché sqlc non compone frammenti.

-- name: WorkOfTest :many
-- Gli incarichi di un collaudo.
select w.id::text as id, w.scope, w.materials, w.expires_at, w.taken_at, w.submitted_at, coalesce(w.report,'')::text as report, (s.name || ' · ' || m.display_name)::text as person, c.ref::text as change, t.ref::text as test, w.approved_at, w.revoked_at, coalesce(am.display_name,'')::text as approver,
 (w.revoked_at is null and w.approved_at is null and w.expires_at > clock_timestamp()
 and exists (select 1 from (
 select sm.tenant_id, sm.member_id, sm.unit_id as supplier_id, s.name || ' · ' || m.display_name as person
 from unit_members sm
 join members m on m.tenant_id=sm.tenant_id and m.id=sm.member_id and m.member_type='supplier'
  and m.status='active' and (m.access_until is null or m.access_until > clock_timestamp())
 join org_units s on s.tenant_id=sm.tenant_id and s.id=sm.unit_id and s.kind='supplier' and not s.archived) u where u.tenant_id=w.tenant_id and u.supplier_id=w.supplier_id and u.member_id=w.recipient_id)
 and exists (select 1 from (
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled') lk where lk.tenant_id=w.tenant_id and lk.test_id=w.test_id and lk.change_id=w.change_id and lk.stage <> 'concluded'))::bool as active, w.change_id::text as other_id
 from supplier_security_work w
 join elements c on c.tenant_id=w.tenant_id and c.id=w.change_id and c.deleted_at is null
 join elements t on t.tenant_id=w.tenant_id and t.id=w.test_id and t.deleted_at is null
 join members m on m.tenant_id=w.tenant_id and m.id=w.recipient_id
 join org_units s on s.tenant_id=w.tenant_id and s.id=w.supplier_id
 left join members am on am.tenant_id=w.tenant_id and am.id=w.approved_by
 where w.test_id=sqlc.arg(id) order by w.created_at desc limit 200;

-- name: WorkOfChange :many
-- Gli incarichi approvati di un cambiamento.
select w.id::text as id, w.scope, w.materials, w.expires_at, w.taken_at, w.submitted_at, coalesce(w.report,'')::text as report, (s.name || ' · ' || m.display_name)::text as person, c.ref::text as change, t.ref::text as test, w.approved_at, w.revoked_at, coalesce(am.display_name,'')::text as approver,
 (w.revoked_at is null and w.approved_at is null and w.expires_at > clock_timestamp()
 and exists (select 1 from (
 select sm.tenant_id, sm.member_id, sm.unit_id as supplier_id, s.name || ' · ' || m.display_name as person
 from unit_members sm
 join members m on m.tenant_id=sm.tenant_id and m.id=sm.member_id and m.member_type='supplier'
  and m.status='active' and (m.access_until is null or m.access_until > clock_timestamp())
 join org_units s on s.tenant_id=sm.tenant_id and s.id=sm.unit_id and s.kind='supplier' and not s.archived) u where u.tenant_id=w.tenant_id and u.supplier_id=w.supplier_id and u.member_id=w.recipient_id)
 and exists (select 1 from (
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled') lk where lk.tenant_id=w.tenant_id and lk.test_id=w.test_id and lk.change_id=w.change_id and lk.stage <> 'concluded'))::bool as active, w.test_id::text as other_id
 from supplier_security_work w
 join elements c on c.tenant_id=w.tenant_id and c.id=w.change_id and c.deleted_at is null
 join elements t on t.tenant_id=w.tenant_id and t.id=w.test_id and t.deleted_at is null
 join members m on m.tenant_id=w.tenant_id and m.id=w.recipient_id
 join org_units s on s.tenant_id=w.tenant_id and s.id=w.supplier_id
 left join members am on am.tenant_id=w.tenant_id and am.id=w.approved_by
 where w.change_id=sqlc.arg(id) and w.approved_at is not null order by w.created_at desc limit 200;

-- name: ActivePeople :many
-- Le persone dei fornitori a cui si può conferire un incarico.
select member_id::text as id, person::text as name from (
 select sm.tenant_id, sm.member_id, sm.unit_id as supplier_id, s.name || ' · ' || m.display_name as person
 from unit_members sm
 join members m on m.tenant_id=sm.tenant_id and m.id=sm.member_id and m.member_type='supplier'
  and m.status='active' and (m.access_until is null or m.access_until > clock_timestamp())
 join org_units s on s.tenant_id=sm.tenant_id and s.id=sm.unit_id and s.kind='supplier' and not s.archived) u order by lower(person),member_id;

-- name: LinkedChanges :many
-- I cambiamenti collegati al collaudo a cui si può ancora conferire un incarico.
select change_id::text as id, (ref || ' · ' || title)::text as name from (
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled') lk where test_id=sqlc.arg(test_id)::uuid and stage <> 'concluded' order by ref;

-- name: LockSecurityTest :exec
select 1 from ext_security_test where element_id=sqlc.arg(test_id)::uuid for update;

-- name: CreateWork :one
-- Senza righe la persona o il cambiamento non sono ammessi, oppure l'incarico c'è già.
insert into supplier_security_work (tenant_id,test_id,change_id,supplier_id,recipient_id,scope,materials,expires_at,created_by)
select u.tenant_id,lk.test_id,lk.change_id,u.supplier_id,u.member_id,sqlc.arg(scope)::text,sqlc.arg(materials)::text,sqlc.arg(expires_at),sqlc.arg(created_by)::uuid
from (
 select sm.tenant_id, sm.member_id, sm.unit_id as supplier_id, s.name || ' · ' || m.display_name as person
 from unit_members sm
 join members m on m.tenant_id=sm.tenant_id and m.id=sm.member_id and m.member_type='supplier'
  and m.status='active' and (m.access_until is null or m.access_until > clock_timestamp())
 join org_units s on s.tenant_id=sm.tenant_id and s.id=sm.unit_id and s.kind='supplier' and not s.archived) u join (
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled') lk on lk.tenant_id=u.tenant_id
where u.member_id=sqlc.arg(member_id)::uuid and lk.test_id=sqlc.arg(test_id)::uuid and lk.change_id=sqlc.arg(change_id)::uuid and lk.stage <> 'concluded'
  and not exists(select 1 from supplier_security_work w where w.recipient_id=sqlc.arg(member_id)::uuid and w.test_id=sqlc.arg(test_id)::uuid and w.change_id=sqlc.arg(change_id)::uuid
     and w.revoked_at is null and w.approved_at is null and (w.expires_at>now() or w.submitted_at is not null))
returning id::text;

-- name: LockWorkChange :one
select change_id::text from supplier_security_work where id=sqlc.arg(id) and test_id=sqlc.arg(test_id)::uuid for update;

-- name: ApproveWork :execrows
update supplier_security_work w set approved_at=now(),approved_by=sqlc.arg(member_id)::uuid
where w.id=sqlc.arg(id) and w.test_id=sqlc.arg(test_id)::uuid and w.revoked_at is null and w.approved_at is null
  and w.submitted_at is not null and exists(select 1 from (
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled') lk where lk.test_id=w.test_id and lk.change_id=w.change_id);

-- name: RevokeWork :execrows
update supplier_security_work w set revoked_at=now(),revoked_by=sqlc.arg(member_id)::uuid
where w.id=sqlc.arg(id) and w.test_id=sqlc.arg(test_id)::uuid and w.revoked_at is null and w.approved_at is null;

-- name: ExternalWork :many
-- Gli incarichi attivi della persona del fornitore.
select w.id::text as id, w.scope, w.materials, w.expires_at, w.taken_at, w.submitted_at, coalesce(w.report,'')::text as report from supplier_security_work w
where w.recipient_id=sqlc.arg(member_id)::uuid and w.revoked_at is null and w.approved_at is null and w.expires_at > clock_timestamp()
 and exists (select 1 from (
 select sm.tenant_id, sm.member_id, sm.unit_id as supplier_id, s.name || ' · ' || m.display_name as person
 from unit_members sm
 join members m on m.tenant_id=sm.tenant_id and m.id=sm.member_id and m.member_type='supplier'
  and m.status='active' and (m.access_until is null or m.access_until > clock_timestamp())
 join org_units s on s.tenant_id=sm.tenant_id and s.id=sm.unit_id and s.kind='supplier' and not s.archived) u where u.tenant_id=w.tenant_id and u.supplier_id=w.supplier_id and u.member_id=w.recipient_id)
 and exists (select 1 from (
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled') lk where lk.tenant_id=w.tenant_id and lk.test_id=w.test_id and lk.change_id=w.change_id and lk.stage <> 'concluded') order by w.expires_at,w.created_at;

-- name: TakeWork :one
-- Prende in carico l'incarico e restituisce il collaudo.
update supplier_security_work w set taken_at=now()
where w.recipient_id=sqlc.arg(member_id)::uuid and w.id=sqlc.arg(id) and w.taken_at is null and w.revoked_at is null and w.approved_at is null and w.expires_at > clock_timestamp()
 and exists (select 1 from (
 select sm.tenant_id, sm.member_id, sm.unit_id as supplier_id, s.name || ' · ' || m.display_name as person
 from unit_members sm
 join members m on m.tenant_id=sm.tenant_id and m.id=sm.member_id and m.member_type='supplier'
  and m.status='active' and (m.access_until is null or m.access_until > clock_timestamp())
 join org_units s on s.tenant_id=sm.tenant_id and s.id=sm.unit_id and s.kind='supplier' and not s.archived) u where u.tenant_id=w.tenant_id and u.supplier_id=w.supplier_id and u.member_id=w.recipient_id)
 and exists (select 1 from (
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled') lk where lk.tenant_id=w.tenant_id and lk.test_id=w.test_id and lk.change_id=w.change_id and lk.stage <> 'concluded') returning w.test_id::text;

-- name: ReturnWork :one
-- Consegna il rapporto dell'incarico preso in carico e restituisce il collaudo.
update supplier_security_work w set submitted_at=now(),report=sqlc.arg(report)::text
where w.recipient_id=sqlc.arg(member_id)::uuid and w.id=sqlc.arg(id) and w.taken_at is not null and w.submitted_at is null and w.revoked_at is null and w.approved_at is null and w.expires_at > clock_timestamp()
 and exists (select 1 from (
 select sm.tenant_id, sm.member_id, sm.unit_id as supplier_id, s.name || ' · ' || m.display_name as person
 from unit_members sm
 join members m on m.tenant_id=sm.tenant_id and m.id=sm.member_id and m.member_type='supplier'
  and m.status='active' and (m.access_until is null or m.access_until > clock_timestamp())
 join org_units s on s.tenant_id=sm.tenant_id and s.id=sm.unit_id and s.kind='supplier' and not s.archived) u where u.tenant_id=w.tenant_id and u.supplier_id=w.supplier_id and u.member_id=w.recipient_id)
 and exists (select 1 from (
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled') lk where lk.tenant_id=w.tenant_id and lk.test_id=w.test_id and lk.change_id=w.change_id and lk.stage <> 'concluded') returning w.test_id::text;
