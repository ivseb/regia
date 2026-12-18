package api

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/demand"
	"regia/internal/modules/sendback"
	"regia/internal/platform/auth"
)

// Ritorno alla richiesta («non fattibile così») e chiusura con restituzione del budget non impegnato:
//
//	GET  /api/v1/demand/settings                         fase di ritorno del demand
//	PUT  /api/v1/demand/settings                         {"return_phase": "Da ridecidere"} (vuota = di partenza),
//	                                                     {"freeze_after_portfolio": true} (in portafoglio si cambia solo il budget)
//	GET  /api/v1/projects/{ref}/return                   stato nel progetto: ritorno aperto, storia, proposte dalle valutazioni
//	POST /api/v1/projects/{ref}/return                   riporta alla richiesta
//	GET  /api/v1/projects/{ref}/close-preview            anteprima della restituzione del budget
//	POST /api/v1/projects/{ref}/close-return             chiude e restituisce il budget non impegnato
//	GET  /api/v1/portal/requests/{ref}/return            il ritorno visto dal business
//	POST /api/v1/portal/requests/{ref}/return/decide     la decisione del business (proceed, variation, close)
func (s *Server) ritornoRoutes(mux *http.ServeMux) {
	s.rit = sendback.New(s.eng, s.fin)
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

// demandSettingsOut: le impostazioni del demand. FreezeAfterPortfolio: da quando la richiesta è in portafoglio si
// cambia solo il budget (demand/frozen.go).
type demandSettingsOut struct {
	*sendback.Settings
	FreezeAfterPortfolio bool `json:"freeze_after_portfolio"`
}

func (s *Server) demandSettingsOf(ctx context.Context, tx pgx.Tx) (*demandSettingsOut, error) {
	st, err := s.rit.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &demandSettingsOut{Settings: st}
	out.FreezeAfterPortfolio, _, err = demand.FreezeSetting(ctx, tx)
	return out, err
}

func (s *Server) demandSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demandSettingsOut, error) {
		return s.demandSettingsOf(r.Context(), tx)
	})
}

// saveDemandSettings salva ciò che il corpo indica: la fase di ritorno, la richiesta ferma in portafoglio, o entrambe.
func (s *Server) saveDemandSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ReturnPhase          *string `json:"return_phase"`
		FreezeAfterPortfolio *bool   `json:"freeze_after_portfolio"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demandSettingsOut, error) {
		ctx, actor := r.Context(), actorOf(r, p)
		// Senza nessuna delle due voci vale il comportamento di prima: la fase di ritorno torna a quella di partenza.
		if in.ReturnPhase != nil || in.FreezeAfterPortfolio == nil {
			phase := ""
			if in.ReturnPhase != nil {
				phase = *in.ReturnPhase
			}
			if _, err := s.rit.PutSettings(ctx, tx, actor, phase); err != nil {
				return nil, err
			}
		}
		if in.FreezeAfterPortfolio != nil {
			if err := demand.SetFreeze(ctx, tx, actor, *in.FreezeAfterPortfolio); err != nil {
				return nil, err
			}
		}
		return s.demandSettingsOf(ctx, tx)
	})
}

func (s *Server) projectReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sendback.ProjectState, error) {
		return s.rit.State(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) createReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sendback.CreateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*sendback.Return, error) {
		return s.rit.Create(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) projectClosePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sendback.ClosePreview, error) {
		return s.rit.ClosePreview(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) closeReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sendback.CloseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sendback.CloseResult, error) {
		return s.rit.Close(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) requestReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sendback.RequestView, error) {
		return s.rit.ForRequest(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) decideReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sendback.DecideInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sendback.DecideResult, error) {
		return s.rit.Decide(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}
