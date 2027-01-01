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
//	                                                     {"freeze_after_portfolio": true} (in portafoglio si cambia solo il budget),
//	                                                     {"business_closes": false} (chi guida il progetto lo chiude senza il business)
//	GET  /api/v1/projects/{ref}/return                   stato nel progetto: ritorno aperto, storia, proposte dalle valutazioni
//	POST /api/v1/projects/{ref}/return                   riporta alla richiesta; {"close": true} propone di chiudere
//	POST /api/v1/projects/{ref}/return/plan-updated      il piano tiene conto dei giorni in più dati dal business
//	GET  /api/v1/projects/{ref}/close-preview            anteprima della restituzione del budget
//	POST /api/v1/projects/{ref}/close-return             chiude e restituisce il budget non impegnato
//	GET  /api/v1/portal/requests/{ref}/return            il ritorno visto dal business
//	POST /api/v1/portal/requests/{ref}/return/decide     la decisione del business (proceed, variation, close)
func (s *Server) returnRoutes(mux *http.ServeMux) {
	s.Sendback = sendback.New(s.Engine, s.Finance, moreMoney{asks: s.Asks})
	mux.HandleFunc("GET /api/v1/demand/settings", shared.InTenant(s.demandSettings))
	mux.HandleFunc("PUT /api/v1/demand/settings", shared.InTenant(s.saveDemandSettings))
	mux.HandleFunc("GET /api/v1/conditions/common-facts", shared.InTenant((&approvalshttp.Server{State: s.State}).CommonConditionFacts))
	mux.HandleFunc("GET /api/v1/projects/{ref}/return", shared.InTenant(s.projectReturn))
	mux.HandleFunc("POST /api/v1/projects/{ref}/return", shared.InTenant(s.createReturn))
	mux.HandleFunc("POST /api/v1/projects/{ref}/return/plan-updated", shared.InTenant(s.planUpdated))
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

// demandSettings restituisce le impostazioni del demand: la fase di ritorno (configurata e in vigore), le fasi tra cui sceglierla e se la richiesta si ferma una volta in portafoglio.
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
		BusinessCloses       *bool   `json:"business_closes"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demandSettingsOut, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		// Senza nessuna voce vale il comportamento di prima: la fase di ritorno torna a quella di partenza.
		if in.ReturnPhase != nil || (in.FreezeAfterPortfolio == nil && in.BusinessCloses == nil) {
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
		if in.BusinessCloses != nil {
			if err := s.Sendback.SetBusinessCloses(ctx, tx, actor, *in.BusinessCloses); err != nil {
				return nil, err
			}
		}
		return s.demandSettingsOf(ctx, tx)
	})
}

// planUpdated: chi guida il progetto dice che il piano tiene conto dei giorni in più dati dal business.
func (s *Server) planUpdated(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sendback.ProjectState, error) {
		return s.Sendback.PlanUpdated(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// projectReturn restituisce lo stato del ritorno di un progetto: richieste collegate, ritorno in attesa e storico, proposte dalle valutazioni negative e, per chi può chiudere, i ritorni di budget.
func (s *Server) projectReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sendback.ProjectState, error) {
		return s.Sendback.State(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// createReturn riporta la richiesta di un progetto al business («non fattibile così»).
func (s *Server) createReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sendback.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*sendback.Return, error) {
		return s.Sendback.Create(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// projectClosePreview mostra che cosa succede chiudendo un progetto (richieste coinvolte, ritorno in attesa del business, budget non impegnato che tornerebbe) senza scrivere nulla.
// Chi non può chiudere il progetto riceve «vietato».
func (s *Server) projectClosePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sendback.ClosePreview, error) {
		return s.Sendback.ClosePreview(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// closeReturn chiude un progetto: il progetto si annulla, la richiesta si chiude e il budget non impegnato torna al padre.
func (s *Server) closeReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sendback.CloseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sendback.CloseResult, error) {
		return s.Sendback.Close(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// requestReturn restituisce il ritorno di una richiesta visto dal business: il ritorno aperto, o l'ultimo deciso, e le decisioni passate.
func (s *Server) requestReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sendback.RequestView, error) {
		return s.Sendback.ForRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// decideReturn registra la decisione del business sul ritorno aperto di una richiesta: proceed (si prosegue, anche con un'alternativa), variation (si prosegue con più budget o più giorni) o close (si chiude).
// Serve essere decisori della richiesta o amministratori; la motivazione è obbligatoria per chi decide da amministratore e per la chiusura.
func (s *Server) decideReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sendback.DecideInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sendback.DecideResult, error) {
		return s.Sendback.Decide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}
