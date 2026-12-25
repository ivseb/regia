package governance

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.comitatiRoutes(mux)
	s.proposalsRoutes(mux) // «Proponi al comitato»
}

// RegisterSessions collega il fascicolo e gli scenari delle sedute.
func RegisterSessions(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/portfolio/control-room", shared.InTenant(s.getCab))
	mux.HandleFunc("POST /api/v1/portfolio/scenarios", shared.InTenant(s.saveScenario))
	mux.HandleFunc("DELETE /api/v1/portfolio/scenarios/{id}", shared.InTenant(s.deleteScenario))
	mux.HandleFunc("GET /api/v1/portfolio/meetings/{id}/pack", shared.InTenant(s.getSessionPackage))
	mux.HandleFunc("POST /api/v1/portfolio/meetings/{id}/minutes", shared.InTenant(s.generateMinutes))
}

// RegisterMeetings collega le operazioni sugli organi e sulle sedute.
func RegisterMeetings(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.calendarRoutes(mux)
	mux.HandleFunc("GET /api/v1/governance/bodies", shared.InTenant(s.listBodies))
	mux.HandleFunc("POST /api/v1/governance/bodies", shared.InTenant(s.createBody))
	mux.HandleFunc("PATCH /api/v1/governance/bodies/{id}", shared.InTenant(s.updateBody))
	mux.HandleFunc("POST /api/v1/governance/bodies/{id}/merge", shared.InTenant(s.mergeBodies))
	mux.HandleFunc("GET /api/v1/governance/bodies/{id}/usage", shared.InTenant(s.bodyUsage))
	mux.HandleFunc("GET /api/v1/governance/meetings", shared.InTenant(s.listMeetings))
	mux.HandleFunc("POST /api/v1/governance/meetings", shared.InTenant(s.createMeeting))
	mux.HandleFunc("GET /api/v1/governance/meetings/{id}", shared.InTenant(s.getMeeting))
	mux.HandleFunc("PATCH /api/v1/governance/meetings/{id}", shared.InTenant(s.updateMeeting))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/status", shared.InTenant(s.meetingStatus))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/items", shared.InTenant(s.addMeetingItem))
	mux.HandleFunc("DELETE /api/v1/governance/meetings/{id}/items/{element}", shared.InTenant(s.removeMeetingItem))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/items/{element}/decision", shared.InTenant(s.meetingDecision))
	mux.HandleFunc("PUT /api/v1/governance/meetings/{id}/attendance", shared.InTenant(s.meetingAttendance))
	mux.HandleFunc("PUT /api/v1/governance/meetings/{id}/minutes", shared.InTenant(s.saveMinutes))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/minutes/approve", shared.InTenant(s.approveMinutes))
}
