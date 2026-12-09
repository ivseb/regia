package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/ritorno"
	"regia/internal/platform/auth"
)

// Ritorno alla richiesta («non fattibile così») e chiusura con restituzione del budget non impegnato:
//
//	GET  /api/v1/demand/settings                         fase di ritorno del demand
//	PUT  /api/v1/demand/settings                         {"return_phase": "Da ridecidere"} (vuota = di partenza)
//	GET  /api/v1/projects/{ref}/return                   stato nel progetto: ritorno aperto, storia, proposte dalle valutazioni
//	POST /api/v1/projects/{ref}/return                   riporta alla richiesta
//	GET  /api/v1/projects/{ref}/close-preview            anteprima della restituzione del budget
//	POST /api/v1/projects/{ref}/close-return             chiude e restituisce il budget non impegnato
//	GET  /api/v1/portal/requests/{ref}/return            il ritorno visto dal business
//	POST /api/v1/portal/requests/{ref}/return/decide     la decisione del business (proceed, variation, close)
func (s *Server) ritornoRoutes(mux *http.ServeMux) {
	s.rit = ritorno.New(s.eng, s.fin)
	mux.HandleFunc("GET /api/v1/demand/settings", inTenant(s.demandSettings))
	mux.HandleFunc("PUT /api/v1/demand/settings", inTenant(s.saveDemandSettings))
	mux.HandleFunc("GET /api/v1/conditions/common-facts", inTenant(s.commonConditionFacts))
	mux.HandleFunc("GET /api/v1/projects/{ref}/return", inTenant(s.projectReturn))
	mux.HandleFunc("POST /api/v1/projects/{ref}/return", inTenant(s.createReturn))
	mux.HandleFunc("GET /api/v1/projects/{ref}/close-preview", inTenant(s.projectClosePreview))
	mux.HandleFunc("POST /api/v1/projects/{ref}/close-return", inTenant(s.closeReturn))
	mux.HandleFunc("GET /api/v1/portal/requests/{ref}/return", inTenant(s.requestReturn))
	mux.HandleFunc("POST /api/v1/portal/requests/{ref}/return/decide", inTenant(s.decideReturn))
}

func (s *Server) demandSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*ritorno.Settings, error) {
		return s.rit.GetSettings(r.Context(), tx)
	})
}

func (s *Server) saveDemandSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ReturnPhase string `json:"return_phase"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*ritorno.Settings, error) {
		return s.rit.PutSettings(r.Context(), tx, actorOf(r, p), in.ReturnPhase)
	})
}

func (s *Server) projectReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*ritorno.ProjectState, error) {
		return s.rit.State(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) createReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ritorno.CreateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*ritorno.Return, error) {
		return s.rit.Create(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) projectClosePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*ritorno.ClosePreview, error) {
		return s.rit.ClosePreview(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) closeReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ritorno.CloseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*ritorno.CloseResult, error) {
		return s.rit.Close(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) requestReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*ritorno.RequestView, error) {
		return s.rit.ForRequest(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) decideReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ritorno.DecideInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*ritorno.DecideResult, error) {
		return s.rit.Decide(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}
