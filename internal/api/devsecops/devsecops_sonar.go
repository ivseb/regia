package devsecops

import (
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	sonarconn "regia/internal/modules/devsecops/connectors/sonar"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/secretbox"
)

// SonarInit riusa il connettore Sonar fornito o lo crea applicando le regole di accesso alla rete privata.
func (s *Server) SonarInit(o shared.Options) {
	s.Sonar = o.Sonar
	if s.Sonar == nil && o.DB != nil {
		box := o.SecretBox
		if box == nil {
			box = secretbox.Random()
		}
		s.Sonar = sonarconn.New(sonarconn.Options{DB: o.DB, Box: box, Dev: o.Dev, AllowPrivate: o.ConnectorAllowPrivate, Log: o.Log})
	}
}

func (s *Server) sonarRoutes(mux *http.ServeMux) {
	const b = "/api/v1/devsecops/sonar"
	mux.HandleFunc("GET "+b+"/integrations", shared.AdminOnly(s.sonarList))
	mux.HandleFunc("POST "+b+"/integrations", shared.AdminSession(s.sonarCreate))
	mux.HandleFunc("GET "+b+"/integrations/{id}", shared.AdminOnly(s.sonarGet))
	mux.HandleFunc("PATCH "+b+"/integrations/{id}", shared.AdminSession(s.sonarUpdate))
	mux.HandleFunc("DELETE "+b+"/integrations/{id}", shared.AdminSession(s.sonarDelete))
	mux.HandleFunc("POST "+b+"/integrations/{id}/test", shared.AdminSession(s.sonarTest))
	mux.HandleFunc("GET "+b+"/integrations/{id}/projects", shared.AdminOnly(s.sonarProjects))
	mux.HandleFunc("PUT "+b+"/integrations/{id}/projects/{project}", shared.AdminSession(s.sonarMapProject))
	mux.HandleFunc("POST "+b+"/integrations/{id}/projects/accept", shared.AdminSession(s.sonarAccept))
	mux.HandleFunc("POST "+b+"/integrations/{id}/discover", shared.AdminOnly(s.sonarDiscover))
	mux.HandleFunc("POST "+b+"/integrations/{id}/sync", shared.AdminOnly(s.sonarSync))
	mux.HandleFunc("GET "+b+"/integrations/{id}/runs", shared.AdminOnly(s.sonarRuns))
	mux.HandleFunc("GET "+b+"/quality", shared.InTenant(s.sonarQuality))
}

func sonarActor(r *http.Request, p *auth.Principal) sonarconn.Actor {
	return sonarconn.Actor{TenantID: p.TenantID, AccountID: p.AccountID, MemberID: p.MemberID, IP: shared.ClientIP(r)}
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

// sonarList elenca le integrazioni con SonarQube configurate nell'organizzazione, con le opzioni che valgono
// per tutte le integrazioni di quel tipo.
func (s *Server) sonarList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Sonar.List(r.Context(), p.TenantID)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, proxyConnectorsOut{AllowPrivate: s.Sonar.AllowPrivate(), Dev: s.Sonar.Dev(), Items: items, Proxy: s.Sonar.Proxy()})
}

// sonarGet restituisce una integrazione con SonarQube per identificativo.
func (s *Server) sonarGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	it, err := s.Sonar.Get(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, it)
}

// sonarCreate crea una integrazione con SonarQube e ne restituisce l'identificativo.
func (s *Server) sonarCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sonarconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.Sonar.Create(r.Context(), sonarActor(r, p), in)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, idOut{ID: id})
}

// sonarUpdate modifica una integrazione con SonarQube; risponde 204 senza corpo.
func (s *Server) sonarUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sonarconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Sonar.Update(r.Context(), sonarActor(r, p), r.PathValue("id"), in); err != nil {
		s.snError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sonarDelete elimina una integrazione con SonarQube; risponde 204 senza corpo.
func (s *Server) sonarDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Sonar.Delete(r.Context(), sonarActor(r, p), r.PathValue("id")); err != nil {
		s.snError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sonarTest prova la connessione di una integrazione con SonarQube usando la configurazione salvata e
// restituisce l'esito.
func (s *Server) sonarTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.Sonar.Test(r.Context(), sonarActor(r, p), r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// sonarProjects elenca i progetti scoperti da una integrazione con SonarQube, con lo stato dell'associazione
// alle applicazioni.
func (s *Server) sonarProjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Sonar.Projects(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}

// sonarMapProject conferma, ignora o annulla l'associazione di il progetto all'applicazione indicata.
func (s *Server) sonarMapProject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sonarconn.MapInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	out, err := s.Sonar.MapProject(r.Context(), sonarActor(r, p), r.PathValue("id"), r.PathValue("project"), in)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// sonarAccept conferma in blocco le associazioni proposte per i progetti indicati; restituisce quante ne ha
// confermate.
func (s *Server) sonarAccept(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	n, err := s.Sonar.AcceptSuggestions(r.Context(), sonarActor(r, p), r.PathValue("id"), in.IDs)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, confirmedOut{Confirmed: n})
}

// sonarDiscover legge da SonarQube i progetti e aggiorna le proposte di associazione alle applicazioni. Se
// SonarQube risponde con un errore, lo restituisce come errore del servizio remoto.
func (s *Server) sonarDiscover(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.Sonar.Discover(r.Context(), sonarActor(r, p), r.PathValue("id"))
	if err != nil {
		s.sonarRemote(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// sonarSync avvia in background una sincronizzazione con SonarQube e restituisce l'identificativo
// dell'esecuzione (202).
func (s *Server) sonarSync(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	run, err := s.Sonar.SyncNow(r.Context(), sonarActor(r, p), r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusAccepted, runOut{RunID: run})
}

// sonarRuns elenca le ultime sincronizzazioni di una integrazione con SonarQube.
func (s *Server) sonarRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Sonar.Runs(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}

// sonarQuality: ?application=<id dell'applicazione>, ?integration=<id>, ?limit=N.
func (s *Server) sonarQuality(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !shared.ActorOf(r, p).Has(rbac.ElementRead) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	q := r.URL.Query()
	f := sonarconn.QualityFilter{ApplicationID: q.Get("application"), IntegrationID: q.Get("integration"), Limit: snLimit(r)}
	var items []sonarconn.Quality
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		items, err = sonarconn.Qualities(r.Context(), tx, f)
		return err
	})
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}
