package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// Budget a tranche (modules/projects/numbers/tranche.go): con la scelta dell'organizzazione accesa (impostazioni dei
// progetti, budget_tranches) il budget disponibile di un progetto è ciò che chi governa il budget ha sbloccato.
//
//	GET  /api/v1/projects/{ref}/tranches   budget approvato, sbloccato, quote assegnate e l'elenco delle tranche
//	POST /api/v1/projects/{ref}/tranches   {"amount_cents": 4000000, "note": "…"}: sblocca una tranche (chi governa il budget)
func (s *Server) projectTrancheRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/projects/{ref}/tranches", shared.InTenant(s.projectTranches))
	mux.HandleFunc("POST /api/v1/projects/{ref}/tranches", shared.InTenant(s.unlockProjectTranche))
}

// projectTranches restituisce il budget approvato e sbloccato del progetto, le quote assegnate e l'elenco delle tranche, dalla più recente.
func (s *Server) projectTranches(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Tranches, error) {
		return s.Projects.GetTranches(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// unlockProjectTranche sblocca una tranche del budget approvato del progetto (`amount_cents`, `note`). Solo per chi governa il budget; la somma delle tranche non supera il budget approvato.
func (s *Server) unlockProjectTranche(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.TrancheInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.Tranches, error) {
		return s.Projects.UnlockTranche(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}
