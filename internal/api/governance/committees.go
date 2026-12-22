package governance

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine/approval"
	"regia/internal/modules/governance"
	"regia/internal/platform/auth"
)

// Comitati: correzione e rettifica delle decisioni di una seduta
// e condizioni delle approvazioni come voci con responsabile e scadenza.
func (s *Server) comitatiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/items/{element}/correction", shared.InTenant(s.meetingCorrection))
	mux.HandleFunc("GET /api/v1/elements/{ref}/approval-conditions", shared.InTenant(s.elementConditions))
	mux.HandleFunc("PATCH /api/v1/approval-conditions/{id}", shared.InTenant(s.updateCondition))
	mux.HandleFunc("POST /api/v1/approval-conditions/{id}/met", shared.InTenant(s.conditionMet(true)))
	mux.HandleFunc("POST /api/v1/approval-conditions/{id}/reopen", shared.InTenant(s.conditionMet(false)))
}

// meetingCorrection corregge la decisione già presa su un punto dell'ordine del giorno di una seduta.
func (s *Server) meetingCorrection(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.CorrectionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.CorrectDecision(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("element"), in)
	})
}

// elementConditions elenca le condizioni di approvazione di un elemento.
func (s *Server) elementConditions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[approval.Condition], error) {
		actor := shared.ActorOf(r, p)
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return itemsOut[approval.Condition]{}, err
		}
		items, err := s.Approvals.ConditionsForElement(r.Context(), tx, actor, el.ID)
		if err != nil {
			return itemsOut[approval.Condition]{}, err
		}
		return itemsOut[approval.Condition]{items}, nil
	})
}

// updateCondition modifica una condizione di approvazione.
func (s *Server) updateCondition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in approval.ConditionPatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*approval.Condition, error) {
		return s.Approvals.UpdateCondition(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// conditionMet segna una condizione di approvazione come soddisfatta o la riapre, secondo la rotta, con una nota facoltativa.
func (s *Server) conditionMet(met bool) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in struct {
			Note string `json:"note"`
		}
		if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*approval.Condition, error) {
			return s.Approvals.SetConditionMet(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), met, in.Note)
		})
	}
}
