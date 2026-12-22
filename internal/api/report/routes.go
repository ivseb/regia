package report

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.portalDocumentsRoutes(mux) // documenti da scrivere dal portale (portal_documents.go)
}

// RegisterReports collega i report dopo l’inizializzazione degli indicatori.
func RegisterReports(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.reportRoutes(mux)
}

// RegisterProjects espone i report sui percorsi del progetto anche se il modulo Demand è spento.
func RegisterProjects(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	b := "/api/v1/projects"
	mux.HandleFunc("GET "+b+"/{ref}/status-reports", shared.InTenant(s.ListStatusReports))
	mux.HandleFunc("GET "+b+"/{ref}/status-reports/prefill", shared.InTenant(s.PrefillStatusReport))
	mux.HandleFunc("POST "+b+"/{ref}/status-reports", shared.InTenant(s.CreateStatusReport))
	mux.HandleFunc("PUT "+b+"/{ref}/status-reports/schedule", shared.InTenant(s.StatusReportSchedule))
	mux.HandleFunc("POST "+b+"/{ref}/status-reports/ask-update", shared.InTenant(s.AskStatusUpdate))
	pr := "/api/v1/project-reports"
	mux.HandleFunc("GET "+pr+"/{id}", shared.InTenant(s.GetStatusReport))
	mux.HandleFunc("PATCH "+pr+"/{id}", shared.InTenant(s.UpdateStatusReport))
	mux.HandleFunc("DELETE "+pr+"/{id}", shared.InTenant(s.DeleteStatusReport))
	mux.HandleFunc("POST "+pr+"/{id}/refresh", shared.InTenant(s.RefreshStatusReport))
	mux.HandleFunc("POST "+pr+"/{id}/submit", shared.InTenant(s.SubmitStatusReport))
	mux.HandleFunc("POST "+pr+"/{id}/acknowledge", shared.InTenant(s.AcknowledgeStatusReport))
	mux.HandleFunc("GET "+pr+"/{id}/compare", shared.InTenant(s.CompareStatusReports))
	mux.HandleFunc("GET "+pr+"/{id}/export.md", shared.InTenant(s.ExportStatusReport))
}
