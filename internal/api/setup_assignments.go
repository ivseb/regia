package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Lo stato di avanzamento non concede permessi e non pubblica configurazioni.
// La delega deve esistere ancora e appartenere al membro o a uno dei suoi gruppi.
type launchTask struct {
	Owner    string `json:"owner"`
	Area     string `json:"area"`
	Kind     string `json:"kind"`
	Key      string `json:"key"`
	State    string `json:"state"`
	Revision int    `json:"revision"`
}

const myTasks = `(o.member_id=$1::uuid or o.group_id in (select member_groups($1::uuid)))`

func (s *Server) launchTasks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	write := r.Method == http.MethodPost
	admin := p.Can(rbac.TenantAdmin)
	var in launchTask
	if write {
		if !decodeJSON(w, r, &in) {
			return
		}
		if !engine.IsUUID(in.Owner) || in.Revision < 0 {
			validationProblem(w, r, "owner", "Delega non valida")
			return
		}
	}
	tenantJSON(s, w, r, p, !write, 200, func(tx pgx.Tx) (any, error) {
		if write {
			var sql string
			args := []any{p.MemberID, in.Owner, in.Revision, in.State}
			switch {
			case admin && in.State == "open" && in.Revision == 0:
				args = []any{p.MemberID, in.Owner}
				sql = `insert into setup_assignments(tenant_id,owner_id,changed_by)
 select app_tenant(),id,$1 from config_owners where id=$2
 on conflict do nothing`
			case admin && in.State == "cancel":
				args = []any{in.Owner, in.Revision}
				sql = `delete from setup_assignments where owner_id=$1 and revision=$2`
			case admin && (in.State == "done" || in.State == "open"):
				sql = `update setup_assignments set changed_by=$1,state=$4,revision=revision+1,changed_at=now()
 where owner_id=$2 and revision=$3 and state<>$4`
			case in.State == "review":
				// Il titolare manda l'incarico in revisione; chi amministra può farlo per chiunque.
				args = append(args, admin)
				sql = `update setup_assignments i set changed_by=$1,state=$4,revision=i.revision+1,changed_at=now()
 from config_owners o where i.owner_id=o.id and i.owner_id=$2 and i.revision=$3 and i.state='open' and ($5::bool or ` + myTasks + `)`
			default:
				return nil, engine.ErrForbidden
			}
			tag, err := tx.Exec(ctx, sql, args...)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, staleGuide()
			}
			if err = avvioAudit(ctx, tx, r, p, "avvio.step.incarico", map[string]any{"owner": in.Owner, "state": in.State, "revision": in.Revision}); err != nil {
				return nil, err
			}
		}
		rows, err := tx.Query(ctx, `select o.id::text,o.area,o.kind,o.key,i.state,i.revision from setup_assignments i
 join config_owners o on o.id=i.owner_id where $2::bool or `+myTasks+` order by o.area,o.id`, p.MemberID, admin)
		if err != nil {
			return nil, err
		}
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[launchTask])
		return map[string]any{"items": items}, err
	})
}
