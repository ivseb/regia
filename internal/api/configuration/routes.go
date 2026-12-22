package configuration

import (
	"net/http"

	"regia/internal/api/shared"
	"regia/internal/platform/rbac"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/audit", shared.Can(rbac.AuditRead, s.auditPage))
	s.projectConfigRoutes(mux)
	s.configOwnerRoutes(mux)
	s.configAuditRoutes(mux)
	s.configRestoreRoutes(mux)
	s.fourEyesRoutes(mux)
}
