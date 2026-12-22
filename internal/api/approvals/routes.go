package approvals

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.approvalPolicyRoutes(mux)
	s.delegationRoutes(mux)
	s.approvalReassignRoutes(mux)
	mux.HandleFunc("GET /api/v1/approvals/inbox", shared.InTenant(s.inbox))
	mux.HandleFunc("POST /api/v1/approvals/steps/{id}/decision", shared.InTenant(s.decide))
	mux.HandleFunc("POST /api/v1/conditions/count", shared.InTenant(s.countCondition))
	mux.HandleFunc("GET /api/v1/conditions/facts", shared.InTenant(s.conditionFacts))
}
