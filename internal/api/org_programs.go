package api

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"regia/internal/modules/programs"
	"regia/internal/platform/auth"
)

func (s *Server) programRoutes(m *http.ServeMux) {
	const base = "/api/v1/org/programs"
	s.defectRoutes(m)
	s.preparationRoutes(m)
	m.HandleFunc("GET "+base, s.sessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) { return programs.Overview(r.Context(), tx, actorOf(r, p)) })
	}))
	m.HandleFunc("GET "+base+"/items", can("element.read", func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		q := r.URL.Query()
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return programs.Items(r.Context(), tx, actorOf(r, p), q.Get("program"), q.Get("mine") == "true")
		})
	}))
	m.HandleFunc("GET "+base+"/configuration", s.sessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return programs.Configuration(r.Context(), tx, actorOf(r, p))
		})
	}))
	m.HandleFunc("POST "+base+"/configuration", s.sessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var a programs.Program
		if !decodeJSON(w, r, &a) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return programs.Save(r.Context(), tx, actorOf(r, p), a, r.URL.Query().Get("preview") == "true")
		})
	}))
	m.HandleFunc("POST "+base+"/items", s.sessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in programs.Publication
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) { return nil, programs.Publish(r.Context(), tx, actorOf(r, p), in) })
	}))
}
