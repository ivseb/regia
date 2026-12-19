package api

// Identità aziendale: regole «gruppo IdP ⇒ ruolo» e coda dei reparti da collocare
// (internal/modules/identityrules).

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/identityrules"
	"regia/internal/platform/auth"
)

func (s *Server) idpRuleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/idp/rules", adminOnly(s.idpRules))
	mux.HandleFunc("POST /api/v1/admin/idp/rules/preview", adminSession(s.idpRulePreview))
	mux.HandleFunc("POST /api/v1/admin/idp/rules", adminSession(s.idpRuleCreate))
	mux.HandleFunc("DELETE /api/v1/admin/idp/rules/{id}", adminSession(s.idpRuleDelete))
	mux.HandleFunc("GET /api/v1/admin/idp/unplaced", adminOnly(s.idpUnplaced))
	mux.HandleFunc("POST /api/v1/admin/idp/unplaced/locate", adminSession(s.idpLocate))
	mux.HandleFunc("POST /api/v1/assignments/{id}/confirm", inTenant(s.confirmAssignment))
}

func (s *Server) idpRules(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		items, err := identityrules.List(r.Context(), tx)
		if err != nil {
			return nil, err
		}
		roles, err := identityrules.RoleOptions(r.Context(), tx)
		return map[string]any{"items": items, "roles": roles}, err
	})
}

func (s *Server) idpRulePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in identityrules.RuleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*identityrules.Preview, error) {
		return identityrules.PreviewRule(r.Context(), tx, in)
	})
}

func (s *Server) idpRuleCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in identityrules.RuleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (map[string]string, error) {
		id, err := identityrules.Create(r.Context(), tx, actorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}

func (s *Server) idpRuleDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, identityrules.Delete(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) idpUnplaced(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		items, err := identityrules.UnplacedQueue(r.Context(), tx)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) idpLocate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Value  string `json:"value"`
		UnitID string `json:"unit_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]int, error) {
		n, err := identityrules.Locate(r.Context(), tx, actorOf(r, p), in.Value, in.UnitID)
		return map[string]int{"people": n}, err
	})
}

func (s *Server) confirmAssignment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, identityrules.Confirm(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}
