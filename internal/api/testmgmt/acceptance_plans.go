package testmgmt

import (
	"encoding/json"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
)

func (s *Server) acceptancePlanRoutes(m *http.ServeMux) {
	const base = "/api/v1/testing/cycles/{id}/acceptance-plan"
	m.HandleFunc("GET "+base, s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return s.TestManagement.AcceptancePlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		})
	}))
	m.HandleFunc("PUT "+base, s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in testmgmt.AcceptancePlan
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
			return nil, s.TestManagement.SavePlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
		})
	}))
	m.HandleFunc("POST "+base+"/conditions", s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in testmgmt.Condition
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
			return nil, s.TestManagement.SetCondition(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
		})
	}))
}
