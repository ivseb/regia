package risk

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// HasOwnRegisterItems dice se il membro ha a che fare con rischi o incidenti: li ha segnalati, creati o
// li segue, oppure è project manager di un progetto a cui sono legati. Serve alla voce di menu per chi non
// legge i registri per intero.
func HasOwnRegisterItems(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	var has bool
	err := tx.QueryRow(ctx, `select exists (
				select 1 from elements e
				join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key in ('risk', 'incident')
				where e.deleted_at is null and not e.is_draft
				  and (e.reporter_id = $1 or e.assignee_id = $1 or e.created_by = $1
				       or exists (select 1 from role_assignments sh where sh.element_id = e.id
				                  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $1))))
				or exists (
				select 1 from role_assignments sh
				join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'project_manager'
				join elements pj on pj.tenant_id = sh.tenant_id and pj.id = sh.element_id and pj.deleted_at is null
				join element_types pt on pt.tenant_id = pj.tenant_id and pt.id = pj.type_id and pt.key = 'project'
				join relations rel on rel.tenant_id = pj.tenant_id
				     and (pj.id in (rel.source_id, rel.target_id)
				          or exists (select 1 from project_requests pr where pr.tenant_id = pj.tenant_id and pr.project_id = pj.id
				                     and pr.request_id in (rel.source_id, rel.target_id)))
				join elements k on k.tenant_id = rel.tenant_id and k.id in (rel.source_id, rel.target_id) and k.deleted_at is null and not k.is_draft
				join element_types kt on kt.tenant_id = k.tenant_id and kt.id = k.type_id and kt.key = 'risk'
				where assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $1))`, memberID).Scan(&has)
	return has, err
}
