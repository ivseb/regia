package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Renovate governato e campagne con ricette (DevSecOps, passo 5).
//
// Per il CI: la configurazione di Renovate generata da Regia (come fix-locks, anche come file
// pronto con format=file) e l'invio degli aggiornamenti aperti dal robot, nel contratto neutro.
// Per l'interfaccia: la politica di Renovate, la configurazione di un servizio con il confronto e
// la proposta con una pull request (solo dove il connettore sa aprirla), le campagne e le ricette.

func (s *Server) devsecopsCampaignRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/renovate-config", inTenant(s.dsoRenovateConfig))
	mux.HandleFunc("POST /api/v1/devsecops/dependency-updates", can(rbac.DevsecopsWrite, s.dsoPushDependencyUpdates))
	mux.HandleFunc("GET /api/v1/devsecops/dependency-updates", inTenant(s.dsoDependencyUpdates))
	mux.HandleFunc("GET /api/v1/devsecops/renovate/services/{id}", inTenant(s.dsoRenovateService))
	mux.HandleFunc("POST /api/v1/devsecops/renovate/services/{id}/read", inTenant(s.dsoRenovateRead))
	mux.HandleFunc("POST /api/v1/devsecops/renovate/services/{id}/propose", inTenant(s.dsoRenovatePropose))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/config/renovate-policy", inTenant(s.vulnRenovatePolicy))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/config/renovate-policy", inTenant(s.vulnSaveRenovatePolicy))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/campaigns", reads(rbac.VulnRead, s.vulnCampaigns))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/campaigns", inTenant(s.vulnOpenCampaign))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/campaigns/{id}", reads(rbac.VulnRead, s.vulnCampaign))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/campaigns/{id}/close", inTenant(s.vulnCloseCampaign))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/recipes", reads(rbac.VulnRead, s.vulnRecipes))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/recipes", inTenant(s.vulnSaveRecipe))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/recipes/{id}", inTenant(s.vulnSaveRecipe))
}

// dsoRenovateConfig: la configurazione generata per un repository o un servizio. Con
// format=file risponde con il solo renovate.json (per `curl -o renovate.json`).
func (s *Server) dsoRenovateConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	ref := strings.TrimSpace(q.Get("repository"))
	if ref == "" {
		ref = strings.TrimSpace(q.Get("service"))
	}
	if ref == "" {
		s.engineError(w, r, engine.Required("repository", "indica il repository (o il servizio)"))
		return
	}
	var v *devsecops.RenovateServiceView
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		v, err = s.dso.RenovateForService(r.Context(), tx, actorOf(r, p), ref)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	if q.Get("format") == "file" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(v.Content))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"service": v.Service, "application": v.AppKey, "criticality": v.Criticality, "path": v.Path,
		"config": v.Config, "locks": v.Locks, "comparison": v.Comparison})
}

func (s *Server) dsoPushDependencyUpdates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		devsecops.DependencyUpdatesInput
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushDependencyUpdates(r.Context(), tx, actorOf(r, p), in.DependencyUpdatesInput)
	})
}

func (s *Server) dsoDependencyUpdates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.dso.DependencyUpdates(r.Context(), tx, actorOf(r, p), q.Get("application"), q.Get("service"), q.Get("risky") == "1")
		return map[string]any{"items": items}, err
	})
}

func (s *Server) dsoRenovateService(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		v, err := s.dso.RenovateForService(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		if v != nil && !s.renovateConnected(v.PullRequestVia) {
			v.PullRequestRepo, v.PullRequestVia = nil, ""
		}
		return v, err
	})
}

// renovateConnected dice se il connettore che apre la pull request (github o gitea) è attivo.
func (s *Server) renovateConnected(via string) bool {
	switch via {
	case "github":
		return s.gh != nil
	case "gitea":
		return s.gt != nil
	}
	return false
}

// renovateView legge la configurazione del servizio per un'azione dell'utente: serve un
// connettore che sappia leggere e scrivere il repository, e i permessi sull'applicazione.
func (s *Server) renovateView(w http.ResponseWriter, r *http.Request, p *auth.Principal) *devsecops.RenovateServiceView {
	var v *devsecops.RenovateServiceView
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		v, err = s.dso.RenovateForService(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return err
	})
	switch {
	case err != nil:
		s.engineError(w, r, err)
		return nil
	case !v.CanPropose:
		s.engineError(w, r, engine.ErrForbidden)
		return nil
	case v.PullRequestRepo == nil || !s.renovateConnected(v.PullRequestVia):
		writeProblem(w, r, http.StatusConflict, "renovate.no_connector", "nessun connettore sa leggere o scrivere questo repository: copia il file e apri la pull request a mano")
		return nil
	}
	return v
}

// dsoRenovateRead rilegge dal repository il file di configurazione di Renovate.
func (s *Server) dsoRenovateRead(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	v := s.renovateView(w, r, p)
	if v == nil {
		return
	}
	var path, content string
	var found bool
	var err error
	if v.PullRequestVia == "gitea" {
		path, content, found, err = s.gt.RenovateFile(r.Context(), p.TenantID, *v.PullRequestRepo)
	} else {
		path, content, found, err = s.gh.RenovateFile(r.Context(), p.TenantID, *v.PullRequestRepo)
	}
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	if !found {
		path, content = devsecops.RenovatePath, ""
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if found {
			if err := s.dso.SaveRepoConfig(r.Context(), tx, v.ServiceID, path, content, "connector"); err != nil {
				return nil, err
			}
		} else if err := s.dso.RepoConfigMissing(r.Context(), tx, v.ServiceID, "connector"); err != nil {
			return nil, err
		}
		return s.dso.RenovateForService(r.Context(), tx, actorOf(r, p), v.ServiceID)
	})
}

// dsoRenovatePropose apre la pull request con la configurazione generata. Mai sul ramo principale.
func (s *Server) dsoRenovatePropose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	v := s.renovateView(w, r, p)
	if v == nil {
		return
	}
	if v.Comparison.Status == "aligned" {
		writeProblem(w, r, http.StatusConflict, "renovate.aligned", "il repository ha già questa configurazione: non c'è niente da proporre")
		return
	}
	title := "Renovate: configurazione dalla politica di Regia"
	body := fmt.Sprintf("Regia propone la configurazione di Renovate di **%s** calcolata dalla politica dell'organizzazione (criticità %s): "+
		"giorni di stabilità prima di proporre una versione, cosa si unisce da sé, niente override decisi dal robot", v.Service, v.Criticality)
	if len(v.Locks) > 0 {
		body += " e i pacchetti bloccati dalle correzioni delle vulnerabilità in corso"
	}
	body += ".\n\nLa pull request non si unisce da sola: rivedila e uniscila tu."
	var pr *ghconn.RenovatePR
	var err error
	if v.PullRequestVia == "gitea" {
		pr, err = s.gt.ProposeRenovate(r.Context(), gtActor(r, p), *v.PullRequestRepo, v.Path, []byte(v.Content), title, body)
	} else {
		pr, err = s.gh.ProposeRenovate(r.Context(), ghActor(r, p), *v.PullRequestRepo, v.Path, []byte(v.Content), title, body)
	}
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if err := s.dso.RecordRenovateProposal(r.Context(), tx, actorOf(r, p), v.ServiceID, pr.Repository, pr.Path, pr.Branch, pr.Number, pr.URL); err != nil {
			return nil, err
		}
		return s.dso.RenovateForService(r.Context(), tx, actorOf(r, p), v.ServiceID)
	})
}

func (s *Server) vulnRenovatePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.GetRenovatePolicy(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) vulnSaveRenovatePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.RenovatePolicy
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.SaveRenovatePolicy(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) vulnCampaigns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		items, err := s.dso.ListCampaigns(r.Context(), tx, actorOf(r, p), devsecops.CampaignFilter{Page: page, Status: q.Get("status"), CVE: q.Get("cve")})
		result := historyResult(items, page)
		result["can_manage"] = devsecops.CanSecure(actorOf(r, p))
		return result, err
	})
}

func (s *Server) vulnOpenCampaign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.CampaignInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.dso.OpenCampaign(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) vulnCampaign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.CampaignDetail(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) vulnCloseCampaign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.CloseCampaign(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Note)
	})
}

func (s *Server) vulnRecipes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.dso.ListRecipes(r.Context(), tx, actorOf(r, p), r.URL.Query().Get("package"))
		return map[string]any{"items": items, "strategies": devsecops.RecipeStrategies(), "can_manage": devsecops.CanSecure(actorOf(r, p))}, err
	})
}

func (s *Server) vulnSaveRecipe(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.RecipeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	tenantJSON(s, w, r, p, false, status, func(tx pgx.Tx) (any, error) {
		return s.dso.SaveRecipe(r.Context(), tx, actorOf(r, p), id, in)
	})
}
