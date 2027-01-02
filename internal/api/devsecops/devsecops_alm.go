package devsecops

import (
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	almconn "regia/internal/modules/devsecops/connectors/alm"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/secretbox"
)

// AlmInit riusa il connettore ALM fornito o lo crea con il database e le regole di accesso alla rete privata.
func (s *Server) AlmInit(o shared.Options) {
	s.ALM = o.ALM
	if s.ALM == nil && o.DB != nil {
		box := o.SecretBox
		if box == nil {
			box = secretbox.Random()
		}
		s.ALM = almconn.New(almconn.Options{DB: o.DB, Box: box, Dev: o.Dev, AllowPrivate: o.ConnectorAllowPrivate, Log: o.Log})
	}
}

func (s *Server) almRoutes(mux *http.ServeMux) {
	const b = "/api/v1/devsecops/alm"
	mux.HandleFunc("GET "+b+"/integrations", shared.AdminOnly(s.almList))
	mux.HandleFunc("POST "+b+"/integrations", shared.AdminSession(s.almCreate))
	mux.HandleFunc("GET "+b+"/integrations/{id}", shared.AdminOnly(s.almGet))
	mux.HandleFunc("PATCH "+b+"/integrations/{id}", shared.AdminSession(s.almUpdate))
	mux.HandleFunc("DELETE "+b+"/integrations/{id}", shared.AdminSession(s.almDelete))
	mux.HandleFunc("POST "+b+"/integrations/{id}/test", shared.AdminSession(s.almTest))
	mux.HandleFunc("GET "+b+"/integrations/{id}/units", shared.AdminOnly(s.almUnits))
	mux.HandleFunc("PUT "+b+"/integrations/{id}/units/{unit}", shared.AdminSession(s.almMapUnit))
	mux.HandleFunc("POST "+b+"/integrations/{id}/units/accept", shared.AdminSession(s.almAccept))
	mux.HandleFunc("POST "+b+"/integrations/{id}/discover", shared.AdminOnly(s.almDiscover))
	mux.HandleFunc("POST "+b+"/integrations/{id}/sync", shared.AdminOnly(s.almSync))
	mux.HandleFunc("GET "+b+"/integrations/{id}/runs", shared.AdminOnly(s.almRuns))
	mux.HandleFunc("GET "+b+"/test-sets", shared.InTenant(s.almTestSets))
}

func almActor(r *http.Request, p *auth.Principal) almconn.Actor {
	return almconn.Actor{TenantID: p.TenantID, AccountID: p.AccountID, MemberID: p.MemberID, IP: shared.ClientIP(r)}
}

// almRemote mostra come errore del servizio remoto ciò che ALM ha risposto.
func (s *Server) almRemote(w http.ResponseWriter, r *http.Request, err error) {
	var ge *ghconn.Error
	if !errors.As(err, &ge) {
		s.ghError(w, r, &ghconn.Error{Status: http.StatusBadGateway, Code: "alm.error", Msg: err.Error()})
		return
	}
	s.ghError(w, r, err)
}

// almList elenca le integrazioni con ALM configurate nell'organizzazione, con le opzioni che valgono per tutte
// le integrazioni di quel tipo.
func (s *Server) almList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.ALM.List(r.Context(), p.TenantID)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, proxyConnectorsOut{AllowPrivate: s.ALM.AllowPrivate(), Dev: s.ALM.Dev(), Items: items, Proxy: s.ALM.Proxy()})
}

// almGet restituisce una integrazione con ALM per identificativo.
func (s *Server) almGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	it, err := s.ALM.Get(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, it)
}

// almCreate crea una integrazione con ALM e ne restituisce l'identificativo.
func (s *Server) almCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in almconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.ALM.Create(r.Context(), almActor(r, p), in)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, idOut{ID: id})
}

// almUpdate modifica una integrazione con ALM; risponde 204 senza corpo.
func (s *Server) almUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in almconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.ALM.Update(r.Context(), almActor(r, p), r.PathValue("id"), in); err != nil {
		s.snError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// almDelete elimina una integrazione con ALM; risponde 204 senza corpo.
func (s *Server) almDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.ALM.Delete(r.Context(), almActor(r, p), r.PathValue("id")); err != nil {
		s.snError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// almTest prova la connessione di una integrazione con ALM usando la configurazione salvata e restituisce
// l'esito.
func (s *Server) almTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.ALM.Test(r.Context(), almActor(r, p), r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// almUnits elenca le unità (progetti, cartelle del Test Lab o valori di campo) scoperti da una integrazione
// con ALM, con lo stato dell'associazione alle applicazioni.
func (s *Server) almUnits(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.ALM.Units(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}

// almMapUnit conferma, ignora o annulla l'associazione di l'unità all'applicazione indicata.
func (s *Server) almMapUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in almconn.MapInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	out, err := s.ALM.MapUnit(r.Context(), almActor(r, p), r.PathValue("id"), r.PathValue("unit"), in)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// almAccept conferma in blocco le associazioni proposte per le unità (progetti, cartelle del Test Lab o valori
// di campo) indicati; restituisce quante ne ha confermate.
func (s *Server) almAccept(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	n, err := s.ALM.AcceptSuggestions(r.Context(), almActor(r, p), r.PathValue("id"), in.IDs)
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, confirmedOut{Confirmed: n})
}

// almDiscover legge da ALM le unità (progetti, cartelle del Test Lab o valori di campo) e aggiorna le proposte
// di associazione alle applicazioni. Se ALM risponde con un errore, lo restituisce come errore del servizio
// remoto.
func (s *Server) almDiscover(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.ALM.Discover(r.Context(), almActor(r, p), r.PathValue("id"))
	if err != nil {
		s.almRemote(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// almSync avvia in background una sincronizzazione con ALM e restituisce l'identificativo dell'esecuzione
// (202); con full=true rilegge tutto invece di proseguire dall'ultimo punto.
func (s *Server) almSync(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	run, err := s.ALM.SyncNow(r.Context(), almActor(r, p), r.PathValue("id"), r.URL.Query().Get("full") == "true")
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusAccepted, runOut{RunID: run})
}

// almRuns elenca le ultime sincronizzazioni di una integrazione con ALM.
func (s *Server) almRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.ALM.Runs(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}

type almTestSetsOut struct {
	Items []almconn.TestSet `json:"items"`
	Total int               `json:"total"`
}

// almTestSets: ?integration=<id>, ?change=<numero o alias>, ?limit=N&offset=N.
func (s *Server) almTestSets(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !shared.ActorOf(r, p).Has(rbac.ElementRead) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	q := r.URL.Query()
	limit, offset := shared.PageParams(r)
	f := almconn.TestSetFilter{IntegrationID: q.Get("integration"), Change: q.Get("change"), Limit: limit, Offset: offset}
	var out almTestSetsOut
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out.Items, out.Total, err = almconn.TestSets(r.Context(), tx, f)
		return err
	})
	if err != nil {
		s.snError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}
