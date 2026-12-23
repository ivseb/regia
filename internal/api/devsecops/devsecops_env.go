package devsecops

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

func (s *Server) envRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/envs", shared.InTenant(s.envList))
	mux.HandleFunc("GET /api/v1/devsecops/env-matrix", shared.InTenant(s.envMatrix))
	mux.HandleFunc("GET /api/v1/devsecops/installations", shared.InTenant(s.envInstallations))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/by-env", shared.Reads(rbac.VulnRead, s.vulnByEnv))
	mux.HandleFunc("GET /api/v1/devsecops/promotion", shared.InTenant(s.envPromotion))
	mux.HandleFunc("GET /api/v1/devsecops/config/branches", shared.InTenant(s.envBranches))
	mux.HandleFunc("PUT /api/v1/devsecops/config/branches", shared.InTenant(s.envSaveBranches))
}

// envPromotion calcola i passaggi tra ambienti dei servizi di un'applicazione, indicata con il parametro
// application (identificativo o chiave).
func (s *Server) envPromotion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	app := r.URL.Query().Get("application")
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.DevSecOps.Promotions(r.Context(), tx, shared.ActorOf(r, p), app)
		return itemsOut{Items: items}, err
	})
}

// envBranches restituisce i rami duraturi configurati per la matrice degli ambienti.
func (s *Server) envBranches(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Branches(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// envSaveBranches salva i rami duraturi; un elenco vuoto vuol dire nessun ramo nella matrice.
func (s *Server) envSaveBranches(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.BranchSettings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SaveBranches(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// envMatrix calcola la matrice applicazioni per ambienti dei servizi che hanno almeno un deploy o un'analisi,
// con i filtri del cruscotto.
func (s *Server) envMatrix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	fl := boardFilter(r)
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.EnvMatrix(r.Context(), tx, shared.ActorOf(r, p), fl)
	})
}

// envInstallations elenca le installazioni dei servizi attivi visibili a chi chiama, filtrabili per team,
// origine, ambiente, esposizione, testo e dismesse (retired=1).
func (s *Server) envInstallations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	fl := devsecops.InstallationFilter{Team: q.Get("team"), Origin: q.Get("origin"), Env: q.Get("environment"), Q: q.Get("q"), Exposure: q.Get("exposure"), Platform: q.Get("platform"), Retired: q.Get("retired") == "1"}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.AllInstallations(r.Context(), tx, shared.ActorOf(r, p), fl)
	})
}

// vulnByEnv calcola la vista delle vulnerabilità per ambiente, con i filtri del cruscotto (team, applicazione,
// gravità, testo) tranne l'ambiente, che li mostra tutti.
func (s *Server) vulnByEnv(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.EnvSecurity(r.Context(), tx, shared.ActorOf(r, p), VulnFilter(r, p))
	})
}

// envList elenca gli ambienti in cui gira almeno una versione, per il selettore dell'ambiente.
func (s *Server) envList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		envs, err := s.DevSecOps.Envs(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOut{Items: envs}, err
	})
}
