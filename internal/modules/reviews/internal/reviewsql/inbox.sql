-- Code: id delle valutazioni più urgenti, ordinate come l'indice delle code. Una valutazione aspetta
-- qualcuno finché la richiesta o il progetto che la chiede è aperto: chiusi o annullati (resolved_at
-- pieno) non chiedono più niente; se si riaprono, la valutazione torna in coda.

-- name: InboxCompileIDs :many
select x.element_id::text from ext_review x
where x.superseded_by is null and x.stage in ('compile','clarification')
  and not exists (select 1 from elements su where su.tenant_id = x.tenant_id
		and su.id = coalesce(x.request_id, x.project_id) and su.resolved_at is not null)
  and (exists (select 1 from questionnaire_assignments qa where qa.review_id = x.element_id and qa.member_id = sqlc.arg(member_id)::uuid)
       or exists (select 1 from role_assignments sh join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id
                  where sh.element_id = x.element_id and ro.key = 'review_owner'
                    and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid)))
  and exists (select 1 from elements e where e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))
order by coalesce(x.compile_due_on, x.due_on) nulls last, x.element_id limit sqlc.arg(max_rows)::int;

-- name: InboxTeamIDs :many
select x.element_id::text from ext_review x
where x.superseded_by is null and x.stage in ('submitted','exam','clarification') and x.unit_id = any(sqlc.arg(teams)::uuid[])
  and not exists (select 1 from elements su where su.tenant_id = x.tenant_id
		and su.id = coalesce(x.request_id, x.project_id) and su.resolved_at is not null)
  and exists (select 1 from elements e where e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))
order by x.due_on nulls last, x.element_id limit sqlc.arg(max_rows)::int;

-- name: InboxRevisitIDs :many
select x.element_id::text from ext_review x
where x.superseded_by is null and x.stage = 'concluded' and x.revisit_at is not null and x.unit_id = any(sqlc.arg(teams)::uuid[])
  and exists (select 1 from elements e where e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))
order by x.due_on nulls last, x.element_id limit sqlc.arg(max_rows)::int;

-- name: InboxDisputeIDs :many
select x.element_id::text from ext_review x
where x.superseded_by is null and x.stage = 'concluded' and x.dispute_at is not null and x.dispute_decided_at is null
  and not exists (select 1 from elements su where su.tenant_id = x.tenant_id
		and su.id = coalesce(x.request_id, x.project_id) and su.resolved_at is not null)
  and ((x.decided_by is distinct from sqlc.arg(member_id)::uuid
        and exists (select 1 from org_units dt where dt.tenant_id = x.tenant_id and dt.id = x.unit_id and dt.manager_id = sqlc.arg(member_id)::uuid))
    -- Chiusa dalle risposte: nessuno l'ha ancora guardata, quindi il disaccordo tocca a tutto il team.
    or (x.answers_close = 'closed' and unit_has_member(x.unit_id, sqlc.arg(member_id)::uuid))
    or (sqlc.arg(is_admin)::bool and not exists (select 1 from org_units dt where dt.tenant_id = x.tenant_id and dt.id = x.unit_id
        and ((dt.manager_id is not null and dt.manager_id is distinct from x.decided_by)
          or (x.answers_close = 'closed' and exists (select 1 from unit_members um where um.tenant_id = dt.tenant_id and um.unit_id = dt.id
            and (um.valid_to is null or um.valid_to >= current_date)))))))
  and exists (select 1 from elements e where e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))
order by x.due_on nulls last, x.element_id limit sqlc.arg(max_rows)::int;

-- name: TeamsOfMember :many
select u.id::text from org_units u
where not u.archived and (u.manager_id = sqlc.arg(member_id)::uuid or unit_has_member(u.id, sqlc.arg(member_id)::uuid))
  and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id);
