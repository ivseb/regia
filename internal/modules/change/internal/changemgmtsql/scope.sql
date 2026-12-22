-- name: BeginScope :exec
with c as (
 update changes set scope_revision=scope_revision+1,scope_review='',authorized_at=null,
 authorized_by=null,authorized_via=null,authorization_ref=null where id=sqlc.arg(id)
 returning tenant_id,id,element_id,scope_revision)
 insert into change_scope_revisions(tenant_id,change_id,revision,snapshot,submitted_by)
 select tenant_id,id,scope_revision,change_scope_snapshot(tenant_id,id,element_id),nullif(sqlc.arg(member)::text,'')::uuid from c;

-- name: ScopeStale :one
select coalesce((select scope_review<>'' from changes where element_id=$1 for update),false)::boolean;

-- name: PendingApprovalRequest :one
select coalesce((select id::text from approval_requests where element_id=sqlc.arg(element_id) and stage=sqlc.arg(stage) and status='pending' order by requested_at desc limit 1),'')::text;

-- name: LockChangeForReview :exec
select 1 from elements e join changes c on c.element_id=e.id where c.id=$1 for update of e,c;
