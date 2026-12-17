package api

import (
	"context"
	"github.com/jackc/pgx/v5"
	"net/http"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
	"slices"
)

// Group membership already accounts for the organization's inheritance setting.
// These are menu preferences only. Never use them to grant or deny API access.
func navigationModules(ctx context.Context, tx pgx.Tx, p *auth.Principal) ([]string, error) {
	if p.Can(rbac.TenantAdmin) || p.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select distinct unnest(modules) as k from group_navigation
 where group_id in (select member_groups($1)) order by k`, p.MemberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

type navigationProfile struct {
	Group    string   `json:"group_id"`
	Modules  []string `json:"modules"`
	Revision string   `json:"revision"`
}

func (s *Server) getNavigation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		rows, err := tx.Query(r.Context(), `select group_id::text,modules,revision::text from group_navigation order by group_id`)
		if err != nil {
			return nil, err
		}
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[navigationProfile])
		return map[string]any{"items": items}, err
	})
}

func (s *Server) setNavigation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in navigationProfile
	if !decodeJSON(w, r, &in) {
		return
	}
	if !engine.IsUUID(in.Group) || in.Modules == nil || len(in.Modules) > len(moduleDefs) {
		validationProblem(w, r, "group_id", "Scegli un gruppo e i moduli da mostrare.")
		return
	}
	for i, k := range in.Modules {
		if _, ok := moduleByKey(k); !ok || slices.Contains(in.Modules[:i], k) {
			validationProblem(w, r, "modules", "Modulo sconosciuto o ripetuto.")
			return
		}
	}
	slices.Sort(in.Modules)
	ctx := r.Context()
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		// Lock the group even for the first edit or a reset. A stale form cannot
		// overwrite a more recent selection or resurrect a deleted group.
		var id string
		if err := tx.QueryRow(ctx, `select id::text from groups where id=$1 and system_kind is null for update`, in.Group).Scan(&id); err != nil {
			return nil, err
		}
		var old string
		if err := tx.QueryRow(ctx, `select coalesce((select revision::text from group_navigation where group_id=$1),'')`, id).Scan(&old); err != nil {
			return nil, err
		}
		if old != in.Revision {
			return nil, engine.ErrConflict
		}
		if len(in.Modules) == 0 {
			if _, err := tx.Exec(ctx, `delete from group_navigation where group_id=$1`, id); err != nil {
				return nil, err
			}
			in.Revision = ""
		} else {
			if err := tx.QueryRow(ctx, `insert into group_navigation(group_id,modules) values($1,$2)
 on conflict (tenant_id,group_id) do update set modules=excluded.modules,revision=excluded.revision
 returning revision::text`, id, in.Modules).Scan(&in.Revision); err != nil {
				return nil, err
			}
		}
		return in, audit.Append(ctx, tx, audit.Event{Action: "tenant.group_navigation", EntityType: "group", EntityID: id, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: clientIP(r), Payload: map[string]any{"modules": in.Modules}})
	})
}
