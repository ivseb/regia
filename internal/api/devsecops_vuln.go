package api

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Vulnerabilità governate (replica/devsecops.md §3.2): cruscotto, elenco, azioni in blocco,
// eccezioni con approvazione, politica di SLA e di escalation con l'anteprima.

func (s *Server) vulnRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/vuln/dashboard", reads(rbac.VulnRead, s.vulnDashboard))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/items", inTenant(s.vulnItems))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/items/{id}", inTenant(s.vulnItem))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/bulk", inTenant(s.vulnBulk))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/manual", inTenant(s.vulnManual))
	mux.HandleFunc("PATCH /api/v1/devsecops/vuln/manual/{id}", inTenant(s.vulnManualUpdate))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/exceptions", inTenant(s.vulnExceptions))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/exceptions", inTenant(s.vulnRequestException))
	mux.HandleFunc("PATCH /api/v1/devsecops/vuln/exceptions/{id}", inTenant(s.vulnExceptionRisk))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/exceptions/{id}/revoke", inTenant(s.vulnRevokeException))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/risks", inTenant(s.vulnRisks))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/config", inTenant(s.vulnConfig))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/config/policy", inTenant(s.vulnSavePolicy))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/config/policy/preview", inTenant(s.vulnPreviewPolicy))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/config/exception-policy", inTenant(s.vulnSaveExceptionPolicy))
	// Triage (dichiarazioni VEX) e vista per CVE.
	s.remedyRoutes(mux)
	mux.HandleFunc("GET /api/v1/devsecops/vuln/cves", reads(rbac.VulnRead, s.vulnCVEs))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/cves/{cve}", reads(rbac.VulnRead, s.vulnCVE))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/statements", reads(rbac.VulnRead, s.vulnStatements))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/statements", inTenant(s.vulnCreateStatement))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/statements/{id}/revoke", inTenant(s.vulnRevokeStatement))
}

func vulnFilter(r *http.Request, p *auth.Principal) devsecops.VulnFilter {
	q := r.URL.Query()
	n := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
	return devsecops.VulnFilter{Team: q.Get("team"), Application: q.Get("application"), Severity: q.Get("severity"), Stage: q.Get("stage"),
		Due: q.Get("due"), Q: q.Get("q"), Mine: q.Get("mine") == "1", Sort: q.Get("sort"), Limit: n("limit"), Offset: n("offset"), Env: q.Get("env"),
		KEV: q.Get("kev") == "1", CVE: q.Get("cve"), Origin: q.Get("origin"), Category: q.Get("category")}
}

func (s *Server) vulnDashboard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.VulnDashboard(r.Context(), tx, actorOf(r, p), vulnFilter(r, p))
	})
}

// seesVulns: la persona legge tutte le vulnerabilità (vuln.read, o amministra). Agli altri restano quelle che
// seguono, cioè le assegnate a loro e quelle dei team di cui sono referenti: l'elenco si restringe da solo e il
// dettaglio si apre solo su quelle.
func seesVulns(p *auth.Principal) bool { return p.Can(rbac.VulnRead) || p.Can(rbac.TenantAdmin) }

func (s *Server) vulnItems(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		fl := vulnFilter(r, p)
		if !seesVulns(p) {
			fl.Followed = true
		}
		return s.dso.ListVulns(r.Context(), tx, actorOf(r, p), fl)
	})
}

func (s *Server) vulnItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !seesVulns(p) {
			if ok, err := devsecops.Follows(r.Context(), tx, p.MemberID, r.PathValue("id")); err != nil {
				return nil, err
			} else if !ok {
				return nil, engine.ErrNotFound
			}
		}
		return s.dso.VulnDetailPage(r.Context(), tx, actorOf(r, p), r.PathValue("id"), historyPage(r))
	})
}

func (s *Server) vulnBulk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.BulkInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.BulkAction(r.Context(), tx, actorOf(r, p), in)
	})
}

// vulnManual registra un rilievo trovato da un penetration test o da un audit.
func (s *Server) vulnManual(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ManualFindingInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.dso.CreateManualFinding(r.Context(), tx, actorOf(r, p), in)
	})
}

// vulnManualUpdate corregge un rilievo inserito a mano (titolo, gravità, descrizione, applicazione).
func (s *Server) vulnManualUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ManualFindingUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.UpdateManualFinding(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) vulnExceptions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		// Chi non legge le vulnerabilità apre le eccezioni e i piani dei team di cui è referente.
		if !seesVulns(p) {
			items, err := s.dso.ListTeamExceptions(r.Context(), tx, p.MemberID, r.URL.Query().Get("status"), page)
			result := historyResult(items, page)
			result["partial"] = true
			return result, err
		}
		items, err := s.dso.ListExceptions(r.Context(), tx, actorOf(r, p), r.URL.Query().Get("status"), page)
		return historyResult(items, page), err
	})
}

func (s *Server) vulnRequestException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ExceptionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		items, err := s.dso.RequestException(r.Context(), tx, actorOf(r, p), in)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) vulnExceptionRisk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Risk string `json:"risk"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.SetExceptionRisk(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Risk)
	})
}

func (s *Server) vulnRevokeException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Comment string `json:"comment"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.RevokeException(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Comment)
	})
}

func (s *Server) vulnRisks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		// La scelta del rischio a cui legare un'eccezione (chiave e titolo): per chi legge i rischi e per chi le
		// eccezioni le chiede o le gestisce. Prima rispondeva a chiunque fosse dentro, anche dal portale.
		if a := actorOf(r, p); !engine.CanReadType(a, risk.RiskType) && !devsecops.CanAct(a) && !a.Has(rbac.DevsecopsAdmin) {
			return nil, engine.ErrForbidden
		}
		items, err := s.dso.RiskChoices(r.Context(), tx, r.URL.Query().Get("q"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) vulnConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.VulnConfig(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) vulnSavePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.VulnPolicy
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		pol, n, err := s.dso.SaveVulnPolicy(r.Context(), tx, actorOf(r, p), in)
		return map[string]any{"policy": pol, "recomputed": n}, err
	})
}

func (s *Server) vulnPreviewPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.VulnPolicy
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.PreviewVulnPolicy(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) vulnSaveExceptionPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Rules []approval.Rule `json:"rules"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	s.submitJSON(w, r, p, vVulnException, "", in, http.StatusOK)
}

func (s *Server) vulnCVEs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.ListCVEs(r.Context(), tx, actorOf(r, p), vulnFilter(r, p))
	})
}

func (s *Server) vulnCVE(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.CVEDetail(r.Context(), tx, actorOf(r, p), r.PathValue("cve"), vulnFilter(r, p), historyPage(r), r.URL.Query().Get("rows") == "1")
	})
}

func (s *Server) vulnStatements(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q := r.URL.Query()
		page := historyPage(r)
		items, err := s.dso.ListStatements(r.Context(), tx, actorOf(r, p), q.Get("cve"), q.Get("state"), page, q.Get("related") == "1")
		return historyResult(items, page), err
	})
}

func (s *Server) vulnCreateStatement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.StatementInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.dso.CreateStatement(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) vulnRevokeStatement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.RevokeStatement(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Note)
	})
}
