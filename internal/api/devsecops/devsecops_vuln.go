package devsecops

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

func (s *Server) vulnRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/vuln/dashboard", shared.Reads(rbac.VulnRead, s.vulnDashboard))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/items", shared.InTenant(s.vulnItems))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/items/{id}", shared.InTenant(s.vulnItem))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/bulk", shared.InTenant(s.vulnBulk))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/manual", shared.InTenant(s.vulnManual))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/results/preview", shared.InTenant(s.previewResults))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/results", shared.InTenant(s.importResults))
	mux.HandleFunc("PATCH /api/v1/devsecops/vuln/manual/{id}", shared.InTenant(s.vulnManualUpdate))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/exceptions", shared.InTenant(s.vulnExceptions))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/exceptions", shared.InTenant(s.vulnRequestException))
	mux.HandleFunc("PATCH /api/v1/devsecops/vuln/exceptions/{id}", shared.InTenant(s.vulnExceptionRisk))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/exceptions/{id}/revoke", shared.InTenant(s.vulnRevokeException))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/risks", shared.InTenant(s.vulnRisks))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/config", shared.InTenant(s.vulnConfig))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/config/policy", shared.InTenant(s.vulnSavePolicy))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/config/policy/preview", shared.InTenant(s.vulnPreviewPolicy))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/config/exception-policy", shared.InTenant(s.vulnSaveExceptionPolicy))
	// Triage (dichiarazioni VEX) e vista per CVE.
	s.remedyRoutes(mux)
	mux.HandleFunc("GET /api/v1/devsecops/vuln/cves", shared.Reads(rbac.VulnRead, s.vulnCVEs))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/cves/{cve}", shared.Reads(rbac.VulnRead, s.vulnCVE))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/statements", shared.Reads(rbac.VulnRead, s.vulnStatements))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/statements", shared.InTenant(s.vulnCreateStatement))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/statements/{id}/revoke", shared.InTenant(s.vulnRevokeStatement))
}

// VulnFilter traduce i parametri della ricerca di vulnerabilità e interpreta i filtri mine e kev come attivi solo con il valore 1.
func VulnFilter(r *http.Request, p *auth.Principal) devsecops.VulnFilter {
	q := r.URL.Query()
	n := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
	return devsecops.VulnFilter{Team: q.Get("team"), Application: q.Get("application"), Severity: q.Get("severity"), Stage: q.Get("stage"),
		Due: q.Get("due"), Q: q.Get("q"), Mine: q.Get("mine") == "1", Sort: q.Get("sort"), Limit: n("limit"), Offset: n("offset"), Env: q.Get("env"),
		KEV: q.Get("kev") == "1", CVE: q.Get("cve"), Origin: q.Get("origin"), Category: q.Get("category")}
}

// vulnDashboard calcola il cruscotto delle vulnerabilità. I filtri su team, applicazione, gravità e testo
// valgono per tutto; stadio e scadenza no.
func (s *Server) vulnDashboard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.VulnDashboard(r.Context(), tx, shared.ActorOf(r, p), VulnFilter(r, p))
	})
}

// SeesVulns: la persona legge tutte le vulnerabilità (vuln.read, o amministra). Agli altri restano quelle che
// seguono, cioè le assegnate a loro e quelle dei team di cui sono referenti: l'elenco si restringe da solo e il
// dettaglio si apre solo su quelle.
func SeesVulns(p *auth.Principal) bool { return p.Can(rbac.VulnRead) || p.Can(rbac.TenantAdmin) }

// vulnItems elenca le vulnerabilità filtrate, le più urgenti prima. Chi non legge tutte le vulnerabilità vede
// solo quelle che segue: le assegnate a sé e quelle dei team di cui è referente.
func (s *Server) vulnItems(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		fl := VulnFilter(r, p)
		if !SeesVulns(p) {
			fl.Followed = true
		}
		return s.DevSecOps.ListVulns(r.Context(), tx, shared.ActorOf(r, p), fl)
	})
}

// vulnItem legge una vulnerabilità con la cronologia degli eventi. Chi non legge tutte le vulnerabilità la
// apre solo se è una di quelle che segue.
func (s *Server) vulnItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !SeesVulns(p) {
			if ok, err := devsecops.Follows(r.Context(), tx, p.MemberID, r.PathValue("id")); err != nil {
				return nil, err
			} else if !ok {
				return nil, engine.ErrNotFound
			}
		}
		return s.DevSecOps.VulnDetailPage(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), historyPage(r))
	})
}

// vulnBulk applica un'azione a più vulnerabilità; quelle in uno stadio che non la ammette si saltano e si
// contano a parte.
func (s *Server) vulnBulk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.BulkInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.BulkAction(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// vulnManual registra un rilievo trovato da un penetration test o da un audit.
func (s *Server) vulnManual(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ManualFindingInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.CreateManualFinding(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// vulnManualUpdate corregge un rilievo inserito a mano (titolo, gravità, descrizione, applicazione).
func (s *Server) vulnManualUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ManualFindingUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.UpdateManualFinding(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// vulnExceptions elenca le eccezioni (le più recenti prima), filtrabili per stato. Chi non legge le
// vulnerabilità vede solo quelle dei team di cui è referente.
func (s *Server) vulnExceptions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		// Chi non legge le vulnerabilità apre le eccezioni e i piani dei team di cui è referente.
		if !SeesVulns(p) {
			items, err := s.DevSecOps.ListTeamExceptions(r.Context(), tx, p.MemberID, r.URL.Query().Get("status"), page)
			result := historyResult(items, page)
			result.Partial = true
			return result, err
		}
		items, err := s.DevSecOps.ListExceptions(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("status"), page)
		return historyResult(items, page), err
	})
}

// vulnRequestException apre un'eccezione per ogni applicazione delle vulnerabilità indicate (201).
func (s *Server) vulnRequestException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ExceptionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		items, err := s.DevSecOps.RequestException(r.Context(), tx, shared.ActorOf(r, p), in)
		return itemsOut{Items: items}, err
	})
}

// vulnExceptionRisk collega un'eccezione a un rischio del registro, o la scollega con risk vuoto.
func (s *Server) vulnExceptionRisk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Risk string `json:"risk"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SetExceptionRisk(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Risk)
	})
}

// vulnRevokeException ritira un'eccezione in attesa o in vigore: le vulnerabilità tornano da correggere.
func (s *Server) vulnRevokeException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Comment string `json:"comment"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.RevokeException(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Comment)
	})
}

// vulnRisks elenca i rischi del registro a cui collegare un'eccezione, cercando per testo (q). Serve poter
// leggere i rischi o agire su DevSecOps.
func (s *Server) vulnRisks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		// La scelta del rischio a cui legare un'eccezione (chiave e titolo): per chi legge i rischi e per chi le
		// eccezioni le chiede o le gestisce. Prima rispondeva a chiunque fosse dentro, anche dal portale.
		if a := shared.ActorOf(r, p); !engine.CanReadType(a, risk.RiskType) && !devsecops.CanAct(a) && !a.Has(rbac.DevsecopsAdmin) {
			return nil, engine.ErrForbidden
		}
		items, err := s.DevSecOps.RiskChoices(r.Context(), tx, r.URL.Query().Get("q"))
		return itemsOut{Items: items}, err
	})
}

// vulnConfig legge la configurazione delle vulnerabilità.
func (s *Server) vulnConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.VulnConfig(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// vulnSavePolicy salva la politica delle vulnerabilità e ricalcola le scadenze di quelle aperte; restituisce
// la politica e quante ne ha ricalcolate.
func (s *Server) vulnSavePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.VulnPolicy
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		pol, n, err := s.DevSecOps.SaveVulnPolicy(r.Context(), tx, shared.ActorOf(r, p), in)
		return policyOut{Policy: pol, Recomputed: n}, err
	})
}

// vulnPreviewPolicy calcola l'effetto di una politica proposta sulle vulnerabilità di oggi, senza salvare
// nulla.
func (s *Server) vulnPreviewPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.VulnPolicy
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.PreviewVulnPolicy(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// vulnSaveExceptionPolicy salva le regole di approvazione delle eccezioni; se serve la doppia firma risponde
// 202 con l'identificativo della proposta.
func (s *Server) vulnSaveExceptionPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Rules []approval.Rule `json:"rules"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VVulnException, "", in, http.StatusOK)
}

// vulnCVEs elenca le vulnerabilità raggruppate per CVE; senza stadio (o «open») le CVE con qualcosa da fare,
// con «all» anche quelle chiuse. Ordine: sfruttate, scadute, gravità.
func (s *Server) vulnCVEs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ListCVEs(r.Context(), tx, shared.ActorOf(r, p), VulnFilter(r, p))
	})
}

// vulnCVE legge una CVE, con gli stessi filtri dell'elenco; con rows=1 anche le righe.
func (s *Server) vulnCVE(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.CVEDetail(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("cve"), VulnFilter(r, p), historyPage(r), r.URL.Query().Get("rows") == "1")
	})
}

// vulnStatements elenca le dichiarazioni sulle CVE (le più recenti prima), filtrabili per CVE e stato (active,
// expired, revoked); con related=1 anche quelle collegate.
func (s *Server) vulnStatements(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q := r.URL.Query()
		page := historyPage(r)
		items, err := s.DevSecOps.ListStatements(r.Context(), tx, shared.ActorOf(r, p), q.Get("cve"), q.Get("state"), page, q.Get("related") == "1")
		return historyResult(items, page), err
	})
}

// vulnCreateStatement scrive una dichiarazione su una CVE e la applica subito ai finding (201).
func (s *Server) vulnCreateStatement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.StatementInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.CreateStatement(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// vulnRevokeStatement ritira una dichiarazione in vigore: i finding che seguiva tornano da correggere.
func (s *Server) vulnRevokeStatement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.RevokeStatement(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}
