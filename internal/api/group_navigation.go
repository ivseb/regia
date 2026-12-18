package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
	"regia/internal/platform/tenant"
)

// Group membership already accounts for the organization's inheritance setting.
// These are menu preferences only. Never use them to grant or deny API access.
func navigationModules(ctx context.Context, tx pgx.Tx, p *auth.Principal) ([]string, error) {
	if p.Can(rbac.TenantAdmin) || p.MemberID == "" {
		return nil, nil
	}
	return tenant.NavigationModules(ctx, tx, p.MemberID)
}

type navigationProfile = tenant.NavigationProfile

func (s *Server) getNavigation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := tenant.NavigationProfiles(r.Context(), tx)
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
		id, err := tenant.LockNavigationGroup(ctx, tx, in.Group)
		if err != nil {
			return nil, err
		}
		old, err := tenant.NavigationRevision(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if old != in.Revision {
			return nil, engine.ErrConflict
		}
		if len(in.Modules) == 0 {
			if err := tenant.DeleteNavigation(ctx, tx, id); err != nil {
				return nil, err
			}
			in.Revision = ""
		} else {
			if in.Revision, err = tenant.SaveNavigation(ctx, tx, id, in.Modules); err != nil {
				return nil, err
			}
		}
		return in, audit.Append(ctx, tx, audit.Event{Action: "tenant.group_navigation", EntityType: "group", EntityID: id, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: clientIP(r), Payload: map[string]any{"modules": in.Modules}})
	})
}
