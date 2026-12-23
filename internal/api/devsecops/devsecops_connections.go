package devsecops

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
)

func (s *Server) connectionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/connections", shared.InTenant(s.connectionList))
	mux.HandleFunc("GET /api/v1/devsecops/connections/{app}", shared.InTenant(s.connectionOf))
	mux.HandleFunc("POST /api/v1/devsecops/connections/{app}/keys", shared.PersonalTenant(s.pipelineKeyCreate))
	mux.HandleFunc("DELETE /api/v1/devsecops/pipeline-keys/{id}", shared.PersonalTenant(s.pipelineKeyRevoke))
}

// connectionList dice, per ogni applicazione, come sta il suo collegamento: `stopped` ha smesso di mandare dati, `part` ne manda una parte, `never` non è mai stata collegata, `all` manda tutto, `supplier` è di un fornitore e non ha una pipeline da collegare. `why` dice che cosa manca e da quando.
func (s *Server) connectionList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ConnectionHealth(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// connectionOf dice che cosa è arrivato finora da un'applicazione e con quali chiavi. La legge chi la può collegare: chi ne risponde o chi configura DevSecOps.
func (s *Server) connectionOf(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ConnectionOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("app"))
	})
}

// pipelineKeyCreate crea la chiave con cui la pipeline di un'applicazione manda dati a Regia. Il segreto è solo in questa risposta. La chiave apre solo gli invii di quell'applicazione.
func (s *Server) pipelineKeyCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.PipelineKeyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.CreatePipelineKey(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("app"), in)
	})
}

// pipelineKeyRevoke toglie una chiave: la pipeline che la usa smette subito di scrivere.
func (s *Server) pipelineKeyRevoke(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return savedOut{ID: r.PathValue("id")}, s.DevSecOps.RevokePipelineKey(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}
