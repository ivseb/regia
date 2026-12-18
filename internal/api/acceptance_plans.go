package api

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
)

func (s *Server) acceptancePlanRoutes(m *http.ServeMux) {
	const base = "/api/v1/testing/cycles/{id}/acceptance-plan"
	m.HandleFunc("GET "+base, s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return s.tm.AcceptancePlan(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		})
	}))
	m.HandleFunc("PUT "+base, s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in testmgmt.AcceptancePlan
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
			return nil, s.tm.SavePlan(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
		})
	}))
	m.HandleFunc("POST "+base+"/conditions", s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in testmgmt.Condition
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
			return nil, s.tm.SetCondition(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
		})
	}))
}
