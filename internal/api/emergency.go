package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/emergency"
	"regia/internal/platform/auth"
)

// Accesso d'emergenza (internal/modules/emergency).
//
//	GET  /api/v1/me/emergency-access             se è acceso, con quali ruoli posso chiederlo, i miei accessi in corso
//	POST /api/v1/me/emergency-access             {"role_id", "unit_id" | "element", "reason", "hours"}
//	GET  /api/v1/emergency-access/reviews        ?status=open|closed: gli accessi da riesaminare che posso vedere
//	POST /api/v1/emergency-access/{id}/review    {"outcome": "justified"|"not_justified", "note"}
//	GET  /api/v1/admin/emergency-access          l'impostazione dell'organizzazione
//	PUT  /api/v1/admin/emergency-access          {"enabled"}
//	PUT  /api/v1/admin/roles/{id}/emergency      {"emergency"}: il segno sul ruolo
func (s *Server) emergencyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/me/emergency-access", inTenant(s.emMine))
	mux.HandleFunc("POST /api/v1/me/emergency-access", sessionTenant(s.emRequest))
	mux.HandleFunc("GET /api/v1/emergency-access/reviews", inTenant(s.emReviews))
	mux.HandleFunc("POST /api/v1/emergency-access/{id}/review", sessionTenant(s.emReview))
	mux.HandleFunc("GET /api/v1/admin/emergency-access", adminOnly(s.emSettings))
	mux.HandleFunc("PUT /api/v1/admin/emergency-access", adminSession(s.emSetEnabled))
	mux.HandleFunc("PUT /api/v1/admin/roles/{id}/emergency", adminSession(s.emMarkRole))
}

func (s *Server) emMine(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*emergency.Me, error) {
		return emergency.Mine(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) emRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in emergency.RequestInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*emergency.Access, error) {
		return emergency.Request(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) emReviews(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "open"
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := emergency.List(r.Context(), tx, actorOf(r, p), status)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) emReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in emergency.ReviewInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, emergency.Review(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) emSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		on, err := emergency.Enabled(r.Context(), tx)
		return map[string]any{"enabled": on, "hours": emergency.MaxHours}, err
	})
}

func (s *Server) emSetEnabled(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, emergency.SetEnabled(r.Context(), tx, actorOf(r, p), in.Enabled)
	})
}

func (s *Server) emMarkRole(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Emergency bool `json:"emergency"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, emergency.SetRoleMark(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Emergency)
	})
}
