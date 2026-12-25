package governance

import (
	"errors"
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/governance"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Il calendario degli organi (modulo governance/calendar*.go): chi siede in un organo crea, sposta e annulla le sue
// sedute, e se le ritrova nel proprio programma di calendario.
func (s *Server) calendarRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/governance/calendar", shared.InTenant(s.scheduleSessions))
	mux.HandleFunc("POST /api/v1/governance/calendar/{id}/change", shared.InTenant(s.changeSessions))
	mux.HandleFunc("POST /api/v1/governance/calendar/{id}/cancel", shared.InTenant(s.cancelSessions))
	mux.HandleFunc("GET /api/v1/governance/meetings/{id}/calendar.ics", shared.InTenant(s.meetingICS))
	// L'indirizzo è di una persona: non si crea simulando un'altra persona né con un token.
	mux.HandleFunc("GET /api/v1/governance/calendar-feed", shared.PersonalTenant(s.getCalendarFeed))
	mux.HandleFunc("POST /api/v1/governance/calendar-feed", shared.PersonalTenant(s.createCalendarFeed))
	mux.HandleFunc("DELETE /api/v1/governance/calendar-feed", shared.PersonalTenant(s.dropCalendarFeed))
	mux.HandleFunc("GET /api/v1/calendar-feeds/{file}", s.readCalendarFeed)
}

// scheduleSessions crea dal calendario di un organo una seduta o, con repeat, una serie. Con preview non cambia nulla e dice quali date verrebbero, quali cadono in un giorno di festa e quali sono già occupate.
func (s *Server) scheduleSessions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.CalendarInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.Preview {
		shared.Quiet(r)
	}
	shared.TenantJSON(s.State, w, r, p, in.Preview, http.StatusOK, func(tx pgx.Tx) (*governance.CalendarCreated, error) {
		return s.GovernanceService.ScheduleSessions(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// changeSessions sposta o modifica una seduta (scope one) o tutta la serie ancora da tenere (scope series). Con preview non cambia nulla e dice che cosa si sposta e quante persone vengono avvisate.
func (s *Server) changeSessions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.CalendarChange
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.Preview {
		shared.Quiet(r)
	}
	shared.TenantJSON(s.State, w, r, p, in.Preview, http.StatusOK, func(tx pgx.Tx) (*governance.SlotsMoveResult, error) {
		return s.GovernanceService.ChangeSessions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// cancelSessions annulla una seduta o tutta la serie ancora da tenere, con la motivazione. Con preview non cambia nulla e dice quante sedute e prenotazioni cadono.
func (s *Server) cancelSessions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.CalendarCancel
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.Preview {
		shared.Quiet(r)
	}
	shared.TenantJSON(s.State, w, r, p, in.Preview, http.StatusOK, func(tx pgx.Tx) (*governance.CalendarCancelled, error) {
		return s.GovernanceService.CancelSessions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// meetingICS scarica una seduta nel formato dei programmi di calendario.
func (s *Server) meetingICS(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out []byte
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) (err error) {
		out, err = s.GovernanceService.MeetingICS(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), s.PublicBase(r))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="regia-seduta.ics"`)
	writeCalendar(w, out)
}

// calendarFeedCreated è la risposta di createCalendarFeed: l'indirizzo completo, che non si può rileggere.
type calendarFeedCreated struct {
	URL string `json:"url"`
}

// getCalendarFeed dice se chi chiama ha un indirizzo personale del calendario e quando è stato letto l'ultima volta.
func (s *Server) getCalendarFeed(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.CalendarFeed, error) {
		return s.GovernanceService.CalendarFeedOf(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// createCalendarFeed crea l'indirizzo personale del calendario. Se ce n'era uno smette di funzionare. L'indirizzo è restituito una sola volta.
func (s *Server) createCalendarFeed(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*calendarFeedCreated, error) {
		token, err := s.GovernanceService.NewCalendarFeed(r.Context(), tx, shared.ActorOf(r, p))
		if err != nil {
			return nil, err
		}
		return &calendarFeedCreated{URL: s.PublicBase(r) + "/api/v1/calendar-feeds/" + token + ".ics"}, nil
	})
}

// dropCalendarFeed spegne l'indirizzo personale del calendario.
func (s *Server) dropCalendarFeed(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.CalendarFeed, error) {
		return &governance.CalendarFeed{}, s.GovernanceService.DropCalendarFeed(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// readCalendarFeed restituisce le sedute degli organi in cui siede la persona a cui appartiene l'indirizzo, nel formato dei programmi di calendario. Non serve una sessione: l'indirizzo stesso è il segreto. Un indirizzo spento o di una persona non più attiva risponde 404.
func (s *Server) readCalendarFeed(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutSuffix(r.PathValue("file"), ".ics")
	if !ok || len(token) > 100 {
		shared.WriteProblem(w, r, http.StatusNotFound, "calendar_feed.not_found", "indirizzo del calendario inesistente")
		return
	}
	out, err := s.GovernanceService.ReadCalendarFeed(r.Context(), s.DB, token, s.PublicBase(r))
	if errors.Is(err, engine.ErrNotFound) {
		shared.WriteProblem(w, r, http.StatusNotFound, "calendar_feed.not_found", "indirizzo del calendario inesistente")
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	writeCalendar(w, out)
}

func writeCalendar(w http.ResponseWriter, out []byte) {
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(out)
}
