package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval"
	"regia/internal/modules/governance"
	"regia/internal/platform/auth"
)

// Comitati (verifica di usabilità, terza ondata): correzione e rettifica delle decisioni di una seduta
// (G11) e condizioni delle approvazioni come voci con responsabile e scadenza (G12).
func (s *Server) comitatiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/items/{element}/correction", inTenant(s.meetingCorrection))
	mux.HandleFunc("GET /api/v1/elements/{ref}/approval-conditions", inTenant(s.elementConditions))
	mux.HandleFunc("PATCH /api/v1/approval-conditions/{id}", inTenant(s.updateCondition))
	mux.HandleFunc("POST /api/v1/approval-conditions/{id}/met", inTenant(s.conditionMet(true)))
	mux.HandleFunc("POST /api/v1/approval-conditions/{id}/reopen", inTenant(s.conditionMet(false)))
}

func (s *Server) meetingCorrection(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.CorrectionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.CorrectDecision(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("element"), in)
	})
}

func (s *Server) elementConditions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		actor := actorOf(r, p)
		el, err := s.eng.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		items, err := s.approvals.ConditionsForElement(r.Context(), tx, actor, el.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items}, nil
	})
}

func (s *Server) updateCondition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in approval.ConditionPatch
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*approval.Condition, error) {
		return s.approvals.UpdateCondition(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) conditionMet(met bool) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in struct {
			Note string `json:"note"`
		}
		if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*approval.Condition, error) {
			return s.approvals.SetConditionMet(r.Context(), tx, actorOf(r, p), r.PathValue("id"), met, in.Note)
		})
	}
}
