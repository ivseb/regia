package calendar

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// Calendari aziendali (docs/development/company-calendar.md).
//
//	GET    /api/v1/calendars                elenco dei calendari, il predefinito per primo (chiunque sia nell'organizzazione)
//	POST   /api/v1/calendars                nuovo calendario (tenant.admin, finance.write, responsabile «organization»)
//	PUT    /api/v1/calendars/{id}           sostituisce un calendario; «default» è il predefinito
//	DELETE /api/v1/calendars/{id}           elimina un calendario (non il predefinito)
//	POST   /api/v1/calendars/preview        un mese di un calendario non ancora salvato: {calendar, month}
func (s *Server) calendarRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/calendars", shared.InTenant(s.listCalendars))
	mux.HandleFunc("POST /api/v1/calendars", shared.InTenant(s.createCalendar))
	mux.HandleFunc("POST /api/v1/calendars/preview", shared.InTenant(s.previewCalendar))
	mux.HandleFunc("PUT /api/v1/calendars/{id}", shared.InTenant(s.saveCalendar))
	mux.HandleFunc("DELETE /api/v1/calendars/{id}", shared.InTenant(s.deleteCalendar))
}

// listCalendars elenca i calendari aziendali, il predefinito per primo; li può leggere chiunque sia nell'organizzazione.
func (s *Server) listCalendars(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.CalendarList, error) {
		return engine.ListCalendars(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// createCalendar crea un calendario aziendale; serve essere amministratore, avere la scrittura sulla finanza o essere responsabile dell'organizzazione.
func (s *Server) createCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.CalendarInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.CalendarView, error) {
		return engine.SaveCalendar(r.Context(), tx, shared.ActorOf(r, p), "", in)
	})
}

// saveCalendar sostituisce un calendario aziendale; con l'identificativo «default» si modifica il predefinito.
func (s *Server) saveCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.CalendarInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.CalendarView, error) {
		return engine.SaveCalendar(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// deleteCalendar elimina un calendario aziendale; il predefinito non si elimina.
func (s *Server) deleteCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, engine.DeleteCalendar(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// previewCalendar mostra un mese di un calendario non ancora salvato, senza scrivere nulla.
func (s *Server) previewCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Calendar engine.CalendarInput `json:"calendar"`
		Month    string               `json:"month"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.CalendarPreview, error) {
		return engine.PreviewCalendar(r.Context(), tx, shared.ActorOf(r, p), in.Calendar, in.Month)
	})
}
