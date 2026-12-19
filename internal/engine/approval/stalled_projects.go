package approval

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// «I tuoi progetti fermi»: le approvazioni aperte sul progetto di cui sono
// project manager (o sul suo work package) che aspettano qualcun altro: quale cancello o richiesta, da
// quando e chi deve decidere. Non entrano nel totale di «Da fare» (non è lavoro mio) e non ripetono né le
// approvazioni chieste da me («In attesa di altri») né quelle che devo decidere io (le «Decisioni»).

// StalledItem è un'approvazione ferma su un progetto del project manager.
type StalledItem struct {
	WaitingItem
	ProjectKey   string `json:"project_key"`
	ProjectTitle string `json:"project_title"`
}

// StalledProjects elenca le approvazioni aperte sui progetti attivi di cui il membro è project manager,
// dalla più vecchia.
func (s *Service) StalledProjects(ctx context.Context, tx pgx.Tx, memberID string) ([]StalledItem, error) {
	if memberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select q.id::text, e.id::text, e.ref, e.title, q.stage, q.subject, q.requested_at, q.due_at, q.reminded_at, p.ref, p.title
		from approval_requests q
		join elements e on e.tenant_id = q.tenant_id and e.id = q.element_id and e.deleted_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join ext_work_package w on w.tenant_id = e.tenant_id and w.element_id = e.id
		join elements p on p.tenant_id = e.tenant_id and p.id = coalesce(w.project_id, e.id) and p.deleted_at is null and p.resolved_at is null
		join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id and t.key = 'project'
		where q.status = 'pending' and q.requested_by is distinct from $1::uuid
		  and exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
			where sh.element_id = p.id and assignment_active(sh.valid_from, sh.expires_at)
			  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $1))
		order by q.requested_at limit 50`, memberID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (StalledItem, error) {
		var x StalledItem
		err := r.Scan(&x.RequestID, &x.ElementID, &x.ElementKey, &x.Title, &x.Stage, &x.Subject, &x.Since, &x.DueAt, &x.RemindedAt, &x.ProjectKey, &x.ProjectTitle)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	kept := out[:0]
	for _, x := range out {
		members, groups, bodies, err := activeAssignees(ctx, tx, x.RequestID)
		if err != nil {
			return nil, err
		}
		if slices.Contains(members, memberID) {
			continue // la decido io: sta in «Decisioni»
		}
		if x.Who, err = deciderNames(ctx, tx, members, groups, bodies); err != nil {
			return nil, err
		}
		kept = append(kept, x)
	}
	return kept, nil
}
