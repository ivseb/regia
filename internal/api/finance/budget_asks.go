package finance

import (
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/finance/asks"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// I soldi chiesti in più per un lavoro già approvato:
//
//	GET  /api/v1/elements/{ref}/budget-asks          a che punto sono, per chi segue la richiesta o il progetto
//	POST /api/v1/finance/budget-asks/{id}/send       chi gestisce i budget manda alla firma una domanda rimasta ferma
//	POST /api/v1/finance/budget-asks/{id}/close      {"note": "…", "included": false} la chiude senza mandarla
//	GET  /api/v1/approvals/steps/{id}/budget-ask     perché si chiedono, per chi firma il budget
func (s *Server) BudgetAskRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/budget-asks", shared.InTenant(s.budgetAsks))
	mux.HandleFunc("POST /api/v1/finance/budget-asks/{id}/send", shared.InTenant(s.sendBudgetAsk))
	mux.HandleFunc("POST /api/v1/finance/budget-asks/{id}/close", shared.InTenant(s.closeBudgetAsk))
	mux.HandleFunc("GET /api/v1/approvals/steps/{id}/budget-ask", shared.InTenant(s.approvalStepBudgetAsk))
}

type budgetAsksOut struct {
	Items []asks.View `json:"items"`
}

// budgetAsks elenca i soldi chiesti in più per una richiesta o un progetto. Li legge chi legge l'elemento; quelli di una
// variazione del progetto solo chi ne vede il budget.
func (s *Server) budgetAsks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*budgetAsksOut, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		el, err := s.Engine.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		out := &budgetAsksOut{Items: []asks.View{}}
		if s.Asks == nil {
			return out, nil
		}
		if out.Items, err = s.Asks.Of(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
		visible := map[string]bool{}
		for _, it := range out.Items {
			if _, known := visible[it.ProjectID]; it.Origin != asks.OriginChange || known {
				continue
			}
			if visible[it.ProjectID], err = s.Projects.BudgetVisibleTo(ctx, tx, actor, it.ProjectID); err != nil {
				return nil, err
			}
		}
		out.Items = slices.DeleteFunc(out.Items, func(it asks.View) bool { return it.Origin == asks.OriginChange && !visible[it.ProjectID] })
		return out, nil
	})
}

// sendBudgetAsk riprova a mandare alla firma i soldi chiesti. Se restano fermi indica il motivo.
// Risponde HTTP 422 (validation.finance.ask_not_waiting) se la domanda non è più da inviare.
func (s *Server) sendBudgetAsk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*asks.Answer, error) {
		if s.Asks == nil {
			return nil, engine.ErrNotFound
		}
		return s.Asks.Send(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// closeBudgetAsk chiude una domanda senza mandarla alla firma, con il motivo che legge chi l'ha fatta.
func (s *Server) closeBudgetAsk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in asks.Answered
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*asks.Answer, error) {
		if s.Asks == nil {
			return nil, engine.ErrNotFound
		}
		status, err := s.Asks.Close(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
		return &asks.Answer{Status: status}, err
	})
}

// signedAsk è ciò che chi firma un budget legge della domanda da cui nasce. Ask manca se il budget non nasce da una domanda.
type signedAsk struct {
	Ask *asks.Signed `json:"ask"`
	// Change: la variazione del progetto che si approva con la stessa firma.
	Change *projects.ChangeRequest `json:"change"`
}

// approvalStepBudgetAsk dice a chi firma un budget perché si chiedono altri soldi e, se nasce da una variazione, che cosa cambia
// nel progetto. Lo legge chi può leggere quel budget (approvalStepBudget).
func (s *Server) approvalStepBudgetAsk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*signedAsk, error) {
		ctx := r.Context()
		reqID, subject, ok, err := s.Approvals.StepRequest(ctx, tx, shared.ActorOf(r, p), r.PathValue("id"))
		switch {
		case err != nil:
			return nil, err
		case !ok && !p.Can("finance.read"):
			return nil, engine.ErrForbidden
		case subject != "budget" || s.Asks == nil:
			return &signedAsk{}, nil
		}
		out := &signedAsk{}
		if out.Ask, err = s.Asks.OfApproval(ctx, tx, reqID); err != nil || out.Ask == nil || out.Ask.Origin != asks.OriginChange {
			return out, err
		}
		// Chi firma approva anche la variazione: la legge tutta, anche se non segue il progetto.
		out.Change, err = s.Projects.ChangeRequest(ctx, tx, engine.SystemReader, out.Ask.SourceID)
		return out, err
	})
}
