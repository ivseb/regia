package devsecops

import (
	"fmt"
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

func (s *Server) devsecopsCampaignRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/renovate-config", shared.InTenant(s.dsoRenovateConfig))
	mux.HandleFunc("POST /api/v1/devsecops/dependency-updates", shared.Can(rbac.DevsecopsWrite, s.dsoPushDependencyUpdates))
	mux.HandleFunc("GET /api/v1/devsecops/dependency-updates", shared.InTenant(s.dsoDependencyUpdates))
	mux.HandleFunc("GET /api/v1/devsecops/renovate/services/{id}", shared.InTenant(s.dsoRenovateService))
	mux.HandleFunc("POST /api/v1/devsecops/renovate/services/{id}/read", shared.InTenant(s.dsoRenovateRead))
	mux.HandleFunc("POST /api/v1/devsecops/renovate/services/{id}/propose", shared.InTenant(s.dsoRenovatePropose))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/config/renovate-policy", shared.InTenant(s.vulnRenovatePolicy))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/config/renovate-policy", shared.InTenant(s.vulnSaveRenovatePolicy))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/campaigns", shared.Reads(rbac.VulnRead, s.vulnCampaigns))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/campaigns", shared.InTenant(s.vulnOpenCampaign))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/campaigns/{id}", shared.Reads(rbac.VulnRead, s.vulnCampaign))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/campaigns/{id}/close", shared.InTenant(s.vulnCloseCampaign))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/recipes", shared.Reads(rbac.VulnRead, s.vulnRecipes))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/recipes", shared.InTenant(s.vulnSaveRecipe))
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/recipes/{id}", shared.InTenant(s.vulnSaveRecipe))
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
		s.EngineError(w, r, engine.Required("repository", "indica il repository (o il servizio)"))
		return
	}
	var v *devsecops.RenovateServiceView
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		v, err = s.DevSecOps.RenovateForService(r.Context(), tx, shared.ActorOf(r, p), ref)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if q.Get("format") == "file" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(v.Content))
		return
	}
	shared.WriteJSON(w, http.StatusOK, dependencyViewOut{Application: v.AppKey, Comparison: v.Comparison, Config: v.Config, Criticality: v.Criticality, Locks: v.Locks, Path: v.Path, Service: v.Service})
}

// dsoPushDependencyUpdates riceve dalla pipeline gli aggiornamenti di dipendenze aperti di un servizio.
// Risponde 202 se qualcosa è cambiato, 200 se erano già noti.
func (s *Server) dsoPushDependencyUpdates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		devsecops.DependencyUpdatesInput
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.DevSecOps.PushDependencyUpdates(r.Context(), tx, shared.ActorOf(r, p), in.DependencyUpdatesInput)
	})
}

// dsoDependencyUpdates elenca gli aggiornamenti di dipendenze aperti di un'applicazione o di un servizio
// (senza filtri, tutti); con risky=1 solo quelli da guardare.
func (s *Server) dsoDependencyUpdates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.DevSecOps.DependencyUpdates(r.Context(), tx, shared.ActorOf(r, p), q.Get("application"), q.Get("service"), q.Get("risky") == "1")
		return itemsOut{Items: items}, err
	})
}

// dsoRenovateService calcola la configurazione di Renovate di un servizio (per identificativo, nome o
// repository). Se il collegamento per aprire le pull request non è configurato, repository e canale della pull
// request non compaiono.
func (s *Server) dsoRenovateService(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		v, err := s.DevSecOps.RenovateForService(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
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
		return s.GitHub != nil
	case "gitea":
		return s.Gitea != nil
	}
	return false
}

// renovateView legge la configurazione del servizio per un'azione dell'utente: serve un
// connettore che sappia leggere e scrivere il repository, e i permessi sull'applicazione.
func (s *Server) renovateView(w http.ResponseWriter, r *http.Request, p *auth.Principal) *devsecops.RenovateServiceView {
	var v *devsecops.RenovateServiceView
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		v, err = s.DevSecOps.RenovateForService(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return err
	})
	switch {
	case err != nil:
		s.EngineError(w, r, err)
		return nil
	case !v.CanPropose:
		s.EngineError(w, r, engine.ErrForbidden)
		return nil
	case v.PullRequestRepo == nil || !s.renovateConnected(v.PullRequestVia):
		shared.WriteProblem(w, r, http.StatusConflict, "renovate.no_connector", "nessun connettore sa leggere o scrivere questo repository: copia il file e apri la pull request a mano")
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
		path, content, found, err = s.Gitea.RenovateFile(r.Context(), p.TenantID, *v.PullRequestRepo)
	} else {
		path, content, found, err = s.GitHub.RenovateFile(r.Context(), p.TenantID, *v.PullRequestRepo)
	}
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	if !found {
		path, content = devsecops.RenovatePath, ""
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if found {
			if err := s.DevSecOps.SaveRepoConfig(r.Context(), tx, v.ServiceID, path, content, "connector"); err != nil {
				return nil, err
			}
		} else if err := s.DevSecOps.RepoConfigMissing(r.Context(), tx, v.ServiceID, "connector"); err != nil {
			return nil, err
		}
		return s.DevSecOps.RenovateForService(r.Context(), tx, shared.ActorOf(r, p), v.ServiceID)
	})
}

// dsoRenovatePropose apre la pull request con la configurazione generata. Mai sul ramo principale.
func (s *Server) dsoRenovatePropose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	v := s.renovateView(w, r, p)
	if v == nil {
		return
	}
	if v.Comparison.Status == "aligned" {
		shared.WriteProblem(w, r, http.StatusConflict, "renovate.aligned", "il repository ha già questa configurazione: non c'è niente da proporre")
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
		pr, err = s.Gitea.ProposeRenovate(r.Context(), gtActor(r, p), *v.PullRequestRepo, v.Path, []byte(v.Content), title, body)
	} else {
		pr, err = s.GitHub.ProposeRenovate(r.Context(), ghActor(r, p), *v.PullRequestRepo, v.Path, []byte(v.Content), title, body)
	}
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if err := s.DevSecOps.RecordRenovateProposal(r.Context(), tx, shared.ActorOf(r, p), v.ServiceID, pr.Repository, pr.Path, pr.Branch, pr.Number, pr.URL); err != nil {
			return nil, err
		}
		return s.DevSecOps.RenovateForService(r.Context(), tx, shared.ActorOf(r, p), v.ServiceID)
	})
}

// vulnRenovatePolicy legge la politica di Renovate dell'organizzazione.
func (s *Server) vulnRenovatePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.GetRenovatePolicy(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// vulnSaveRenovatePolicy salva la politica di Renovate. Solo chi cura la sicurezza.
func (s *Server) vulnSaveRenovatePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.RenovatePolicy
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SaveRenovatePolicy(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// vulnCampaigns elenca le campagne di correzione con l'avanzamento, prima quelle aperte per scadenza; filtri
// per stato e CVE.
func (s *Server) vulnCampaigns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		items, err := s.DevSecOps.ListCampaigns(r.Context(), tx, shared.ActorOf(r, p), devsecops.CampaignFilter{Page: page, Status: q.Get("status"), CVE: q.Get("cve")})
		result := historyResult(items, page)
		canManage := devsecops.CanSecure(shared.ActorOf(r, p))
		result.CanManage = &canManage
		return result, err
	})
}

// vulnOpenCampaign apre una campagna di correzione (201). Solo chi cura la sicurezza.
func (s *Server) vulnOpenCampaign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.CampaignInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.OpenCampaign(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// vulnCampaign legge una campagna di correzione per identificativo o numero (CMP-n), con i suoi bersagli.
func (s *Server) vulnCampaign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.CampaignDetail(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// vulnCloseCampaign chiude una campagna di correzione; se non tutti i bersagli sono chiusi o esclusi serve una
// nota.
func (s *Server) vulnCloseCampaign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.CloseCampaign(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

// vulnRecipes elenca le ricette di correzione e le strategie disponibili; con package le ricette di quel
// pacchetto vengono prima.
func (s *Server) vulnRecipes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.DevSecOps.ListRecipes(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("package"))
		return recipesOut{CanManage: devsecops.CanSecure(shared.ActorOf(r, p)), Items: items, Strategies: devsecops.RecipeStrategies()}, err
	})
}

// vulnSaveRecipe crea (POST) o modifica (PUT) una ricetta di correzione. Solo chi cura la sicurezza.
func (s *Server) vulnSaveRecipe(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.RecipeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	shared.TenantJSON(s.State, w, r, p, false, status, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SaveRecipe(r.Context(), tx, shared.ActorOf(r, p), id, in)
	})
}
