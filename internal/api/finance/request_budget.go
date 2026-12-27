package finance

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/platform/auth"
)

// requireMoneyVisible: i soldi di una richiesta li legge chi legge la richiesta; quelli di un progetto solo chi ne vede il
// budget, che non è tutto il team. La richiesta e il progetto danno gli stessi numeri: senza questo controllo chi vede solo
// il progetto leggerebbe da qui ciò che la pagina del progetto gli nasconde.
func (s *Server) requireMoneyVisible(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) error {
	el, err := s.Engine.Get(ctx, tx, a, ref)
	if err != nil || el.TypeKey != "project" || s.Projects == nil {
		return err
	}
	ok, err := s.Projects.BudgetVisibleTo(ctx, tx, a, el.ID)
	if err == nil && !ok {
		err = engine.ErrForbidden
	}
	return err
}

// requestFinance restituisce i totali economici di una richiesta o di un progetto.
func (s *Server) requestFinance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.Totals, error) {
		if err := s.requireMoneyVisible(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref")); err != nil {
			return nil, err
		}
		return s.Finance.RequestTotals(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// requestBudget restituisce il budget di una richiesta come lo si scrive nella sua pagina: voci, aree che possono pagare e quanto ne resta.
func (s *Server) requestBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.RequestSheet, error) {
		return s.Finance.RequestSheetOf(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("fiscal_year_id"))
	})
}

// saveRequestBudget salva il budget di una richiesta e, se chiesto, lo manda in approvazione o chiede i soldi che mancano all'area.
func (s *Server) saveRequestBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.SheetInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.RequestSheet, error) {
		return s.Finance.SaveRequestSheet(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// deleteRequestBudget elimina la bozza del budget di una richiesta.
func (s *Server) deleteRequestBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Finance.DeleteRequestSheet(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("fiscal_year_id"))
	})
}
