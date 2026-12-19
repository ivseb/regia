package api

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"regia/internal/modules/workareas"
	"regia/internal/platform/auth"
)

func (s *Server) areaRoutes(m *http.ServeMux) {
	const base = "/api/v1/work-areas"
	s.defectRoutes(m)
	s.preparationRoutes(m)
	m.HandleFunc("GET "+base, s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) { return workareas.Overview(r.Context(), tx, actorOf(r, p)) })
	}))
	m.HandleFunc("GET "+base+"/items", can("element.read", func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		q := r.URL.Query()
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return workareas.Items(r.Context(), tx, actorOf(r, p), q.Get("area"), q.Get("mine") == "true")
		})
	}))
	m.HandleFunc("GET "+base+"/configuration", s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return workareas.Configuration(r.Context(), tx, actorOf(r, p))
		})
	}))
	m.HandleFunc("POST "+base+"/configuration", s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var a workareas.Area
		if !decodeJSON(w, r, &a) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return workareas.Save(r.Context(), tx, actorOf(r, p), a, r.URL.Query().Get("preview") == "true")
		})
	}))
	m.HandleFunc("POST "+base+"/items", s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in workareas.Publication
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) { return nil, workareas.Publish(r.Context(), tx, actorOf(r, p), in) })
	}))
}
