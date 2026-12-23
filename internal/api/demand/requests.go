package demand

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// ProjectLed: il processo che la richiesta segue fa nascere il progetto da solo (una regola con l'azione
// create_project). Da lì in poi valutazioni, requisiti, piano e gate di rilascio si seguono sul progetto.
func (s *Server) ProjectLed(ctx context.Context, tx pgx.Tx, el *engine.Element) bool {
	if el.TypeKey != projects.RequestType {
		return false
	}
	wf := s.loadPcWorkflow(ctx, tx, el)
	return wf != nil && slices.ContainsFunc(wf.Rules, func(r engine.Rule) bool {
		return slices.ContainsFunc(r.Actions, func(a engine.Action) bool { return a.Kind == projects.ActionCreateProject })
	})
}

// createRequest crea una richiesta di demand.
func (s *Server) createRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.NewRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var el *engine.Element
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		el, err = s.Demand.Create(r.Context(), tx, shared.ActorOf(r, p), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	// Analisi all'invio (se accesa): in background, dopo il salvataggio; non ferma mai la creazione.
	s.StartSubmitAnalysis(r, p, el)
	w.Header().Set("Location", "/api/v1/elements/"+el.Key)
	shared.WriteJSON(w, http.StatusCreated, el)
}

// updateRequest modifica i dati di una richiesta; i campi non indicati restano come sono.
func (s *Server) updateRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.Data
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	for _, field := range demand.ClearableEstimates() {
		if shared.PatchField(r, field) != shared.PatchNull {
			continue
		}
		if slices.Contains(in.Clear, field) {
			shared.ProblemField(w, r, http.StatusUnprocessableEntity, "validation", i18n.Tc(ctx, "request.patch.duplicate"), "clear")
			return
		}
		in.Clear = append(in.Clear, field)
	}
	if in.OnlyBudget() {
		// In portafoglio il contenuto è fermo, ma il budget si cambia ancora (demand/frozen.go).
		ctx = demand.BudgetOnly(ctx)
	}
	// La finanza serve a dire da quale unità attinge già il budget, quando si corregge l'unità richiedente.
	err := s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{Finance: p.Can(rbac.FinanceRead)}, func(tx pgx.Tx) error {
		if fix, err := s.Demand.OnlyCorrections(ctx, tx, shared.ActorOf(r, p), r.PathValue("id"), in); err != nil {
			return err
		} else if fix {
			ctx = demand.BudgetOnly(ctx)
		}
		// Chiusa, in approvazione o ferma in portafoglio la richiesta non si modifica (ritirare l'approvazione, riaprire).
		if err := s.Engine.CheckEditableByID(ctx, tx, shared.ActorOf(r, p), r.PathValue("id")); err != nil {
			return err
		}
		return s.Demand.UpdateData(ctx, tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
