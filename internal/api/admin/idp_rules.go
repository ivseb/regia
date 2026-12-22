package admin

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/identityrules"
	"regia/internal/platform/auth"
)

func (s *Server) idpRuleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/idp/rules", shared.AdminOnly(s.idpRules))
	mux.HandleFunc("POST /api/v1/admin/idp/rules/preview", shared.AdminSession(s.idpRulePreview))
	mux.HandleFunc("POST /api/v1/admin/idp/rules", shared.AdminSession(s.idpRuleCreate))
	mux.HandleFunc("DELETE /api/v1/admin/idp/rules/{id}", shared.AdminSession(s.idpRuleDelete))
	mux.HandleFunc("GET /api/v1/admin/idp/unplaced", shared.AdminOnly(s.idpUnplaced))
	mux.HandleFunc("POST /api/v1/admin/idp/unplaced/locate", shared.AdminSession(s.idpLocate))
	mux.HandleFunc("POST /api/v1/assignments/{id}/confirm", shared.InTenant(s.confirmAssignment))
}

func (s *Server) idpRules(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (idpRulesResponse, error) {
		items, err := identityrules.List(r.Context(), tx)
		if err != nil {
			return idpRulesResponse{}, err
		}
		roles, err := identityrules.RoleOptions(r.Context(), tx)
		return idpRulesResponse{Items: items, Roles: roles}, err
	})
}

func (s *Server) idpRulePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in identityrules.RuleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*identityrules.Preview, error) {
		return identityrules.PreviewRule(r.Context(), tx, in)
	})
}

func (s *Server) idpRuleCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in identityrules.RuleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (map[string]string, error) {
		id, err := identityrules.Create(r.Context(), tx, shared.ActorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}

func (s *Server) idpRuleDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, identityrules.Delete(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) idpUnplaced(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (unplacedResponse, error) {
		items, err := identityrules.UnplacedQueue(r.Context(), tx)
		return unplacedResponse{Items: items}, err
	})
}

func (s *Server) idpLocate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Value  string `json:"value"`
		UnitID string `json:"unit_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]int, error) {
		n, err := identityrules.Locate(r.Context(), tx, shared.ActorOf(r, p), in.Value, in.UnitID)
		return map[string]int{"people": n}, err
	})
}

func (s *Server) confirmAssignment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, identityrules.Confirm(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}
