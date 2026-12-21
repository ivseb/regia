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

func (s *Server) dsoFixLocks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q := r.URL.Query()
		return s.DevSecOps.FixLocks(r.Context(), tx, shared.ActorOf(r, p), q.Get("repository"), q.Get("service"))
	})
}

func (s *Server) vulnFixes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	n := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
	fl := devsecops.FixFilter{Status: q.Get("status"), Verdict: q.Get("verdict"), Application: q.Get("application"),
		Service: q.Get("service"), Q: q.Get("q"), Limit: n("limit"), Offset: n("offset")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ListFixes(r.Context(), tx, shared.ActorOf(r, p), fl)
	})
}

func (s *Server) vulnFix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.FixDetail(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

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

func (s *Server) vulnOverrideDebts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		items, err := s.DevSecOps.OverrideDebts(r.Context(), tx, shared.ActorOf(r, p), page)
		return historyResult(items, page), err
	})
}

func (s *Server) vulnFixPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.GetFixPolicy(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) vulnSaveFixPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.FixPolicy
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		v, n, err := s.DevSecOps.SaveFixPolicy(r.Context(), tx, shared.ActorOf(r, p), in)
		return map[string]any{"policy": v, "recomputed": n}, err
	})
}
