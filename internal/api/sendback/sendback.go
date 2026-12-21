package sendback

import (
	"context"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	approvalshttp "regia/internal/api/approvals"
	"regia/internal/api/shared"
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
func (s *Server) returnRoutes(mux *http.ServeMux) {
	s.Sendback = sendback.New(s.Engine, s.Finance)
	mux.HandleFunc("GET /api/v1/demand/settings", shared.InTenant(s.demandSettings))
	mux.HandleFunc("PUT /api/v1/demand/settings", shared.InTenant(s.saveDemandSettings))
	mux.HandleFunc("GET /api/v1/conditions/common-facts", shared.InTenant((&approvalshttp.Server{State: s.State}).CommonConditionFacts))
	mux.HandleFunc("GET /api/v1/projects/{ref}/return", shared.InTenant(s.projectReturn))
	mux.HandleFunc("POST /api/v1/projects/{ref}/return", shared.InTenant(s.createReturn))
	mux.HandleFunc("GET /api/v1/projects/{ref}/close-preview", shared.InTenant(s.projectClosePreview))
	mux.HandleFunc("POST /api/v1/projects/{ref}/close-return", shared.InTenant(s.closeReturn))
	mux.HandleFunc("GET /api/v1/portal/requests/{ref}/return", shared.InTenant(s.requestReturn))
	mux.HandleFunc("POST /api/v1/portal/requests/{ref}/return/decide", shared.InTenant(s.decideReturn))
}

// demandSettingsOut: le impostazioni del demand. FreezeAfterPortfolio: da quando la richiesta è in portafoglio si
// cambia solo il budget (demand/frozen.go).
type demandSettingsOut struct {
	*sendback.Settings
	FreezeAfterPortfolio bool `json:"freeze_after_portfolio"`
}

func (s *Server) demandSettingsOf(ctx context.Context, tx pgx.Tx) (*demandSettingsOut, error) {
	st, err := s.Sendback.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &demandSettingsOut{Settings: st}
	out.FreezeAfterPortfolio, _, err = demand.FreezeSetting(ctx, tx)
	return out, err
}

func (s *Server) demandSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demandSettingsOut, error) {
		return s.demandSettingsOf(r.Context(), tx)
	})
}

// saveDemandSettings salva ciò che il corpo indica: la fase di ritorno, la richiesta ferma in portafoglio, o entrambe.
func (s *Server) saveDemandSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ReturnPhase          *string `json:"return_phase"`
		FreezeAfterPortfolio *bool   `json:"freeze_after_portfolio"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demandSettingsOut, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		// Senza nessuna delle due voci vale il comportamento di prima: la fase di ritorno torna a quella di partenza.
		if in.ReturnPhase != nil || in.FreezeAfterPortfolio == nil {
			phase := ""
			if in.ReturnPhase != nil {
				phase = *in.ReturnPhase
			}
			if _, err := s.Sendback.PutSettings(ctx, tx, actor, phase); err != nil {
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
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sendback.ProjectState, error) {
		return s.Sendback.State(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) createReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sendback.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*sendback.Return, error) {
		return s.Sendback.Create(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) projectClosePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sendback.ClosePreview, error) {
		return s.Sendback.ClosePreview(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) closeReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sendback.CloseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sendback.CloseResult, error) {
		return s.Sendback.Close(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) requestReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sendback.RequestView, error) {
		return s.Sendback.ForRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) decideReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sendback.DecideInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sendback.DecideResult, error) {
		return s.Sendback.Decide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}
