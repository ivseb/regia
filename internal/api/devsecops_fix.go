package api

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Correzioni delle vulnerabilità (DevSecOps, passo 3): il correttore del CI manda il resoconto
// del tentativo, Regia lo giudica con la politica e chiede la firma per il giallo e il rosso.
// Il CI legge anche i pacchetti bloccati, per dire a Renovate di non toccarli.

func (s *Server) devsecopsFixRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/devsecops/fix-attempts", can(rbac.DevsecopsWrite, s.dsoPushFixAttempt))
	mux.HandleFunc("GET /api/v1/devsecops/fix-locks", inTenant(s.dsoFixLocks))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/fixes", reads(rbac.VulnRead, s.vulnFixes))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/fixes/{id}", reads(rbac.VulnRead, s.vulnFix))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/fixes/{id}/decision", inTenant(s.vulnDecideFix))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/fixes/{id}/withdraw", inTenant(s.vulnWithdrawFix))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/override-debts", reads(rbac.VulnRead, s.vulnOverrideDebts))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/config/fix-policy", inTenant(s.vulnFixPolicy))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/config/fix-policy", inTenant(s.vulnSaveFixPolicy))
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
		return s.dso.PushFixAttempt(r.Context(), tx, actorOf(r, p), in.FixAttempt)
	})
}

func (s *Server) dsoFixLocks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q := r.URL.Query()
		return s.dso.FixLocks(r.Context(), tx, actorOf(r, p), q.Get("repository"), q.Get("service"))
	})
}

func (s *Server) vulnFixes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	n := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
	fl := devsecops.FixFilter{Status: q.Get("status"), Verdict: q.Get("verdict"), Application: q.Get("application"),
		Service: q.Get("service"), Q: q.Get("q"), Limit: n("limit"), Offset: n("offset")}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.ListFixes(r.Context(), tx, actorOf(r, p), fl)
	})
}

func (s *Server) vulnFix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.FixDetail(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) vulnDecideFix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.DecideFix(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Decision, in.Note)
	})
}

func (s *Server) vulnWithdrawFix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.WithdrawFix(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Note)
	})
}

func (s *Server) vulnOverrideDebts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		items, err := s.dso.OverrideDebts(r.Context(), tx, actorOf(r, p), page)
		return historyResult(items, page), err
	})
}

func (s *Server) vulnFixPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.GetFixPolicy(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) vulnSaveFixPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.FixPolicy
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		v, n, err := s.dso.SaveFixPolicy(r.Context(), tx, actorOf(r, p), in)
		return map[string]any{"policy": v, "recomputed": n}, err
	})
}
