package api

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	sonarconn "regia/internal/modules/devsecops/connectors/sonar"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/secretbox"
)

// Configurazione → Sonar (DevSecOps, connettore SonarQube Server / SonarQube Cloud in sola
// lettura). Le regole stanno in internal/modules/devsecops/connectors/sonar; il job periodico
// parte da serve.go.
//
//   - Configurazione, progetti, sincronizzazioni: come gli altri connettori, lettura con
//     tenant.admin (anche con un token API), modifiche solo con una sessione.
//   - Qualità del codice di un'applicazione: chi legge le applicazioni (element.read).

func (s *Server) sonarInit(o Options) {
	s.sonar = o.Sonar
	if s.sonar == nil && o.DB != nil {
		box := o.SecretBox
		if box == nil {
			box = secretbox.Random()
		}
		s.sonar = sonarconn.New(sonarconn.Options{DB: o.DB, Box: box, Dev: o.Dev, AllowPrivate: o.ConnectorAllowPrivate, Log: o.Log})
	}
}

func (s *Server) sonarRoutes(mux *http.ServeMux) {
	const b = "/api/v1/devsecops/sonar"
	mux.HandleFunc("GET "+b+"/integrations", adminOnly(s.sonarList))
	mux.HandleFunc("POST "+b+"/integrations", adminSession(s.sonarCreate))
	mux.HandleFunc("GET "+b+"/integrations/{id}", adminOnly(s.sonarGet))
	mux.HandleFunc("PATCH "+b+"/integrations/{id}", adminSession(s.sonarUpdate))
	mux.HandleFunc("DELETE "+b+"/integrations/{id}", adminSession(s.sonarDelete))
	mux.HandleFunc("POST "+b+"/integrations/{id}/test", adminSession(s.sonarTest))
	mux.HandleFunc("GET "+b+"/integrations/{id}/projects", adminOnly(s.sonarProjects))
	mux.HandleFunc("PUT "+b+"/integrations/{id}/projects/{project}", adminSession(s.sonarMapProject))
	mux.HandleFunc("POST "+b+"/integrations/{id}/projects/accept", adminSession(s.sonarAccept))
	mux.HandleFunc("POST "+b+"/integrations/{id}/discover", adminOnly(s.sonarDiscover))
	mux.HandleFunc("POST "+b+"/integrations/{id}/sync", adminOnly(s.sonarSync))
	mux.HandleFunc("GET "+b+"/integrations/{id}/runs", adminOnly(s.sonarRuns))
	mux.HandleFunc("GET "+b+"/quality", inTenant(s.sonarQuality))
}

func sonarActor(r *http.Request, p *auth.Principal) sonarconn.Actor {
	return sonarconn.Actor{TenantID: p.TenantID, AccountID: p.AccountID, MemberID: p.MemberID, IP: clientIP(r)}
}

// sonarRemote mostra come errore del servizio remoto ciò che Sonar ha risposto.
func (s *Server) sonarRemote(w http.ResponseWriter, r *http.Request, err error) {
	var ge *ghconn.Error
	if !errors.As(err, &ge) {
		s.ghError(w, r, &ghconn.Error{Status: http.StatusBadGateway, Code: "sonar.error", Msg: err.Error()})
		return
	}
	s.ghError(w, r, err)
}

func (s *Server) sonarList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.sonar.List(r.Context(), p.TenantID)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "allow_private": s.sonar.AllowPrivate(), "dev": s.sonar.Dev(), "proxy": s.sonar.Proxy()})
}

func (s *Server) sonarGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	it, err := s.sonar.Get(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) sonarCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sonarconn.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := s.sonar.Create(r.Context(), sonarActor(r, p), in)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) sonarUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sonarconn.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := s.sonar.Update(r.Context(), sonarActor(r, p), r.PathValue("id"), in); err != nil {
		s.snError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) sonarDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.sonar.Delete(r.Context(), sonarActor(r, p), r.PathValue("id")); err != nil {
		s.snError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) sonarTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.sonar.Test(r.Context(), sonarActor(r, p), r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) sonarProjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.sonar.Projects(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) sonarMapProject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sonarconn.MapInput
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.sonar.MapProject(r.Context(), sonarActor(r, p), r.PathValue("id"), r.PathValue("project"), in)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) sonarAccept(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	n, err := s.sonar.AcceptSuggestions(r.Context(), sonarActor(r, p), r.PathValue("id"), in.IDs)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"confirmed": n})
}

func (s *Server) sonarDiscover(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.sonar.Discover(r.Context(), sonarActor(r, p), r.PathValue("id"))
	if err != nil {
		s.sonarRemote(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) sonarSync(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	run, err := s.sonar.SyncNow(r.Context(), sonarActor(r, p), r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run_id": run})
}

func (s *Server) sonarRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.sonar.Runs(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// sonarQuality: ?application=<id dell'applicazione>, ?integration=<id>, ?limit=N.
func (s *Server) sonarQuality(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !actorOf(r, p).Has(rbac.ElementRead) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	q := r.URL.Query()
	f := sonarconn.QualityFilter{ApplicationID: q.Get("application"), IntegrationID: q.Get("integration"), Limit: snLimit(r)}
	var items []sonarconn.Quality
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		items, err = sonarconn.Qualities(r.Context(), tx, f)
		return err
	})
	if err != nil {
		s.snError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
