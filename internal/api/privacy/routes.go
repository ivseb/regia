package privacy

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/privacy/home", shared.InTenant(s.privacyHome))
	mux.HandleFunc("GET /api/v1/privacy/treatments", shared.InTenant(s.privacyTreatments))
	mux.HandleFunc("POST /api/v1/privacy/treatments", shared.InTenant(s.privacyCreateTreatment))
	mux.HandleFunc("GET /api/v1/privacy/treatments.csv", shared.InTenant(s.privacyCSV))
	mux.HandleFunc("GET /api/v1/privacy/treatments/{id}", shared.InTenant(s.privacyTreatment))
	mux.HandleFunc("PUT /api/v1/privacy/treatments/{id}", shared.InTenant(s.privacyUpdateTreatment))
	mux.HandleFunc("DELETE /api/v1/privacy/treatments/{id}", shared.InTenant(s.privacyDeleteTreatment))
	mux.HandleFunc("GET /api/v1/privacy/treatments/{id}/dpia", shared.InTenant(s.privacyDPIA))
	mux.HandleFunc("PUT /api/v1/privacy/treatments/{id}/dpia", shared.InTenant(s.privacySaveDPIA))
	mux.HandleFunc("POST /api/v1/privacy/treatments/{id}/dpia/transition", shared.InTenant(s.privacyDPIATransition))
	mux.HandleFunc("GET /api/v1/privacy/dpias", shared.InTenant(s.privacyDPIAs))
	mux.HandleFunc("GET /api/v1/privacy/breaches", shared.InTenant(s.privacyBreaches))
	mux.HandleFunc("POST /api/v1/privacy/breaches", shared.InTenant(s.privacyReportBreach))
	mux.HandleFunc("GET /api/v1/privacy/breaches/{id}", shared.InTenant(s.privacyBreach))
	mux.HandleFunc("PUT /api/v1/privacy/breaches/{id}", shared.InTenant(s.privacySetBreach))
	mux.HandleFunc("POST /api/v1/privacy/breaches/{id}/notification", shared.InTenant(s.privacyNotifyBreach))
	mux.HandleFunc("GET /api/v1/privacy/flows", shared.InTenant(s.privacyFlows))
}
