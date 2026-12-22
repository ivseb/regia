package emergency

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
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
	mux.HandleFunc("GET /api/v1/me/emergency-access", shared.InTenant(s.emMine))
	mux.HandleFunc("POST /api/v1/me/emergency-access", shared.SessionTenant(s.emRequest))
	mux.HandleFunc("GET /api/v1/emergency-access/reviews", shared.InTenant(s.emReviews))
	mux.HandleFunc("POST /api/v1/emergency-access/{id}/review", shared.SessionTenant(s.emReview))
	mux.HandleFunc("GET /api/v1/admin/emergency-access", shared.AdminOnly(s.emSettings))
	mux.HandleFunc("PUT /api/v1/admin/emergency-access", shared.AdminSession(s.emSetEnabled))
	mux.HandleFunc("PUT /api/v1/admin/roles/{id}/emergency", shared.AdminSession(s.emMarkRole))
}

// emMine dice alla persona che chiama se l'accesso d'emergenza è acceso, con quali ruoli lo può chiedere e quali accessi ha in corso.
func (s *Server) emMine(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*emergency.Me, error) {
		return emergency.Mine(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// emRequest chiede un accesso d'emergenza con un ruolo su un'unità o su un elemento, con motivazione e durata in ore.
// L'accesso scade da solo, si chiede una volta per bersaglio, avvisa il responsabile e chi amministra e resta da riesaminare.
func (s *Server) emRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in emergency.RequestInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*emergency.Access, error) {
		return emergency.Request(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// emReviews elenca gli accessi d'emergenza da riesaminare (status=open, il predefinito) o già riesaminati (status=closed) che chi chiama può vedere: tutti per chi amministra, quelli delle proprie unità per un responsabile.
func (s *Server) emReviews(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "open"
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := emergency.List(r.Context(), tx, shared.ActorOf(r, p), status)
		return accessList{Items: items}, err
	})
}

// emReview chiude il riesame di un accesso d'emergenza indicando se era giustificato o no.
// Lo fa il responsabile dell'unità o chi amministra, non chi ha chiesto l'accesso; se non era giustificato e l'accesso è ancora in corso, finisce subito.
func (s *Server) emReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in emergency.ReviewInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, emergency.Review(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// emSettings dice se l'accesso d'emergenza è acceso nell'organizzazione e quante ore al massimo può durare; riservato a chi amministra.
func (s *Server) emSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		on, err := emergency.Enabled(r.Context(), tx)
		return settings{Enabled: on, Hours: emergency.MaxHours}, err
	})
}

// emSetEnabled accende o spegne l'accesso d'emergenza dell'organizzazione; riservato a chi amministra.
func (s *Server) emSetEnabled(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, emergency.SetEnabled(r.Context(), tx, shared.ActorOf(r, p), in.Enabled)
	})
}

// emMarkRole marca o smarca un ruolo come «può chiedere accesso d'emergenza».
// Si possono marcare solo i ruoli senza permessi di amministrazione o di configurazione.
func (s *Server) emMarkRole(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Emergency bool `json:"emergency"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, emergency.SetRoleMark(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Emergency)
	})
}

type accessList struct {
	Items []emergency.Access `json:"items"`
}

type settings struct {
	Enabled bool `json:"enabled"`
	Hours   int  `json:"hours"`
}
