package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// Calendari aziendali (docs/sviluppo/calendario-aziendale.md).
//
//	GET    /api/v1/calendars                elenco dei calendari, il predefinito per primo (chiunque sia nell'organizzazione)
//	POST   /api/v1/calendars                nuovo calendario (tenant.admin, finance.write, responsabile «organization»)
//	PUT    /api/v1/calendars/{id}           sostituisce un calendario; «default» è il predefinito
//	DELETE /api/v1/calendars/{id}           elimina un calendario (non il predefinito)
//	POST   /api/v1/calendars/preview        un mese di un calendario non ancora salvato: {calendar, month}
func (s *Server) calendarRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/calendars", inTenant(s.listCalendars))
	mux.HandleFunc("POST /api/v1/calendars", inTenant(s.createCalendar))
	mux.HandleFunc("POST /api/v1/calendars/preview", inTenant(s.previewCalendar))
	mux.HandleFunc("PUT /api/v1/calendars/{id}", inTenant(s.saveCalendar))
	mux.HandleFunc("DELETE /api/v1/calendars/{id}", inTenant(s.deleteCalendar))
}

func (s *Server) listCalendars(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.CalendarList, error) {
		return engine.ListCalendars(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) createCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.CalendarInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.CalendarView, error) {
		return engine.SaveCalendar(r.Context(), tx, actorOf(r, p), "", in)
	})
}

func (s *Server) saveCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.CalendarInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.CalendarView, error) {
		return engine.SaveCalendar(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deleteCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, engine.DeleteCalendar(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) previewCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Calendar engine.CalendarInput `json:"calendar"`
		Month    string               `json:"month"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.CalendarPreview, error) {
		return engine.PreviewCalendar(r.Context(), tx, actorOf(r, p), in.Calendar, in.Month)
	})
}
