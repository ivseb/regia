package processes

import (
	"net/http"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.guideRoutes(mux)
	pa := func(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
		return shared.InTenant(h)
	}
	mux.HandleFunc("GET /api/v1/processes", pa(s.listProcesses))
	mux.HandleFunc("POST /api/v1/processes", pa(s.createProcess))
	mux.HandleFunc("POST /api/v1/processes/import", pa(s.importProcess))
	mux.HandleFunc("POST /api/v1/conditions/check", shared.InTenant(s.checkCondition))
	mux.HandleFunc("GET /api/v1/processes/{ref}", pa(s.getProcess))
	mux.HandleFunc("PATCH /api/v1/processes/{ref}", pa(s.updateProcess))
	mux.HandleFunc("GET /api/v1/processes/{ref}/versions/{number}", pa(s.getProcessVersion))
	mux.HandleFunc("POST /api/v1/processes/{ref}/versions/{number}/restore", pa(s.restoreProcessVersion))
	mux.HandleFunc("GET /api/v1/processes/{ref}/export", pa(s.exportProcess))
	mux.HandleFunc("PUT /api/v1/processes/{ref}/draft", pa(s.saveDraft))
	mux.HandleFunc("POST /api/v1/processes/{ref}/changes", pa(s.applyChanges))
	mux.HandleFunc("GET /api/v1/element-links", pa(s.elementLinks))
	mux.HandleFunc("DELETE /api/v1/processes/{ref}/draft", pa(s.discardDraft))
	mux.HandleFunc("POST /api/v1/processes/{ref}/publish", pa(s.publishProcess))
	mux.HandleFunc("POST /api/v1/processes/{ref}/migration/preview", pa(s.previewMigration))
	mux.HandleFunc("POST /api/v1/processes/{ref}/migration", pa(s.migrateProcess))
	mux.HandleFunc("GET /api/v1/process-catalog", pa(s.processCatalog))
	mux.HandleFunc("GET /api/v1/processes/{ref}/meta", pa(s.processMeta))
	mux.HandleFunc("POST /api/v1/rules/preview", pa(s.previewRule))
	mux.HandleFunc("GET /api/v1/processes/{ref}/rules/{rule}/runs", pa(s.ruleRuns))
	mux.HandleFunc("GET /api/v1/automation/settings", pa(s.automationSettings))
	mux.HandleFunc("PUT /api/v1/automation/settings", pa(s.setAutomationSettings))
	mux.HandleFunc("GET /api/v1/automation/runs", pa(s.automationRuns))
	mux.HandleFunc("POST /api/v1/processes/{ref}/check", pa(s.checkDefinition))
}
