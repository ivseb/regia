package devsecops

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

func (s *Server) devsecopsFixRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/devsecops/fix-attempts", shared.Can(rbac.DevsecopsWrite, s.dsoPushFixAttempt))
	mux.HandleFunc("GET /api/v1/devsecops/fix-locks", shared.InTenant(s.dsoFixLocks))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/fixes", shared.Reads(rbac.VulnRead, s.vulnFixes))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/fixes/{id}", shared.Reads(rbac.VulnRead, s.vulnFix))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/fixes/{id}/decision", shared.InTenant(s.vulnDecideFix))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/fixes/{id}/withdraw", shared.InTenant(s.vulnWithdrawFix))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/override-debts", shared.Reads(rbac.VulnRead, s.vulnOverrideDebts))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/config/fix-policy", shared.InTenant(s.vulnFixPolicy))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/config/fix-policy", shared.InTenant(s.vulnSaveFixPolicy))
}

// dsoPushFixAttempt riceve dalla pipeline il resoconto di un tentativo di correzione; lo stesso tentativo si
// aggiorna e il verdetto si ricalcola.
func (s *Server) dsoPushFixAttempt(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.FixAttempt
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.DevSecOps.PushFixAttempt(r.Context(), tx, shared.ActorOf(r, p), in.FixAttempt)
	})
}

// dsoFixLocks elenca i pacchetti delle correzioni in corso di un repository o di un servizio e la regola
// pronta per Renovate.
func (s *Server) dsoFixLocks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q := r.URL.Query()
		return s.DevSecOps.FixLocks(r.Context(), tx, shared.ActorOf(r, p), q.Get("repository"), q.Get("service"))
	})
}

// vulnFixes elenca le correzioni, prima quelle che aspettano una firma; filtri per stato, verdetto,
// applicazione, servizio e testo.
func (s *Server) vulnFixes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	n := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
	fl := devsecops.FixFilter{Status: q.Get("status"), Verdict: q.Get("verdict"), Application: q.Get("application"),
		Service: q.Get("service"), Q: q.Get("q"), Limit: n("limit"), Offset: n("offset")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ListFixes(r.Context(), tx, shared.ActorOf(r, p), fl)
	})
}

// vulnFix legge una correzione per identificativo o numero (FX-n).
func (s *Server) vulnFix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.FixDetail(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// vulnDecideFix firma o respinge una correzione gialla o rossa, con una nota.
func (s *Server) vulnDecideFix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.DecideFix(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Decision, in.Note)
	})
}

// vulnWithdrawFix ritira una correzione che ha rotto qualcosa o che non va più rilasciata; l'orologio delle
// vulnerabilità non si ferma.
func (s *Server) vulnWithdrawFix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.WithdrawFix(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

// vulnOverrideDebts elenca gli override ancora aperti, i più vecchi prima, a pagine.
func (s *Server) vulnOverrideDebts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		items, err := s.DevSecOps.OverrideDebts(r.Context(), tx, shared.ActorOf(r, p), page)
		return historyResult(items, page), err
	})
}

// vulnFixPolicy legge la politica del verdetto delle correzioni.
func (s *Server) vulnFixPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.GetFixPolicy(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// vulnSaveFixPolicy salva la politica del verdetto e rivaluta i tentativi ancora in corso; restituisce la
// politica e quanti ne ha ricalcolati.
func (s *Server) vulnSaveFixPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.FixPolicy
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		v, n, err := s.DevSecOps.SaveFixPolicy(r.Context(), tx, shared.ActorOf(r, p), in)
		return policyOut{Policy: v, Recomputed: n}, err
	})
}
