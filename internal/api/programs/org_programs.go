package programs

import (
	"encoding/json"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	testmgmthttp "regia/internal/api/testmgmt"
	"regia/internal/modules/programs"
	"regia/internal/platform/auth"
)

func (s *Server) programRoutes(m *http.ServeMux) {
	const base = "/api/v1/org/programs"
	s.defectRoutes(m)
	(&testmgmthttp.Server{State: s.State}).PreparationRoutes(m)
	m.HandleFunc("GET "+base, s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return programs.Overview(r.Context(), tx, shared.ActorOf(r, p))
		})
	}))
	m.HandleFunc("GET "+base+"/items", shared.Can("element.read", func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		q := r.URL.Query()
		shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return programs.Items(r.Context(), tx, shared.ActorOf(r, p), q.Get("program"), q.Get("mine") == "true")
		})
	}))
	m.HandleFunc("GET "+base+"/configuration", s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return programs.Configuration(r.Context(), tx, shared.ActorOf(r, p))
		})
	}))
	m.HandleFunc("POST "+base+"/configuration", s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var a programs.Program
		if !shared.DecodeJSON(w, r, &a) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
			return programs.Save(r.Context(), tx, shared.ActorOf(r, p), a, r.URL.Query().Get("preview") == "true")
		})
	}))
	m.HandleFunc("POST "+base+"/items", s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in programs.Publication
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) { return nil, programs.Publish(r.Context(), tx, shared.ActorOf(r, p), in) })
	}))
}
