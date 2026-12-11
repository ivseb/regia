package api

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// L'agenda prenotabile degli organi (ondata 5, C10; modulo governance/booking.go e slots.go): un organo
// pubblica finestre, chi porta un progetto, una richiesta o un work package ne prenota una, e dopo la seduta
// l'organo promette e consegna l'esito.
func (s *Server) agendaInit(mux *http.ServeMux) {
	s.gov.SetMilestones(s.esitoMilestone)
	mux.HandleFunc("GET /api/v1/governance/slots", inTenant(s.listSlots))
	mux.HandleFunc("GET /api/v1/governance/bodies/{id}/slots", inTenant(s.listBodySlots))
	mux.HandleFunc("POST /api/v1/governance/bodies/{id}/slots", inTenant(s.publishSlots))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/slot/cancel", inTenant(s.cancelSlot))
	mux.HandleFunc("POST /api/v1/governance/slots/move", inTenant(s.moveSlots))
	mux.HandleFunc("GET /api/v1/governance/bookings", inTenant(s.listElementBookings))
	mux.HandleFunc("GET /api/v1/governance/meetings/{id}/bookings", inTenant(s.listMeetingBookings))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/bookings", inTenant(s.bookWindow))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/bookings/{booking}/cancel", inTenant(s.cancelBooking))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/bookings/{booking}/promise", inTenant(s.promiseOutcome))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/bookings/{booking}/deliver", inTenant(s.deliverOutcome))
}

// Governance è il servizio degli organi (per i lavori a tempo di cmd/regia).
func (s *Server) Governance() *governance.Service { return s.gov }

// esitoMilestone crea o sposta la milestone «Esito <organo>» nel piano del progetto. Agisce per conto del
// sistema: chi promette l'esito non pianifica il progetto.
func (s *Server) esitoMilestone(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, existingID, title string, date time.Time) (string, error) {
	if s.proj == nil {
		return "", nil
	}
	if existingID != "" {
		_, err := tx.Exec(ctx, `update elements set start_at = $2, due_at = $2 where id = $1 and deleted_at is null`, existingID, date)
		return existingID, err
	}
	sys := engine.Actor{AccountID: actor.AccountID, MemberID: actor.MemberID, IP: actor.IP, Permissions: []string{"*"}}
	v, err := s.proj.CreateItem(ctx, tx, sys, projectID, projects.ItemInput{Kind: projects.TypeMilestone, Title: title, Date: date.Format(time.DateOnly)})
	if err != nil {
		return "", err
	}
	return v.ID, nil
}

func slotRange(w http.ResponseWriter, r *http.Request) (from, to *time.Time, ok bool) {
	q := r.URL.Query()
	parse := func(name string) (*time.Time, bool) {
		v := q.Get(name)
		if v == "" {
			return nil, true
		}
		t, err := time.Parse(time.DateOnly, v)
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, "request.invalid_param", name+" deve essere una data AAAA-MM-GG")
			return nil, false
		}
		return &t, true
	}
	if from, ok = parse("from"); !ok {
		return
	}
	to, ok = parse("to")
	return
}

// listSlots: le finestre di tutti gli organi prenotabili (o di uno, con ?body=); con ?open=1 solo quelle libere.
func (s *Server) listSlots(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	from, to, ok := slotRange(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.SlotList, error) {
		return s.gov.Slots(r.Context(), tx, actorOf(r, p), q.Get("body"), from, to, q.Get("open") == "1")
	})
}

func (s *Server) listBodySlots(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	from, to, ok := slotRange(w, r)
	if !ok {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.SlotList, error) {
		return s.gov.Slots(r.Context(), tx, actorOf(r, p), r.PathValue("id"), from, to, r.URL.Query().Get("open") == "1")
	})
}

func (s *Server) publishSlots(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.SlotsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Preview {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		quiet(r)
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.SlotsResult, error) {
		return s.gov.PublishSlots(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

// moveSlots: «Cambia giorno o ora» su una serie di finestre (con preview = true solo l'anteprima).
func (s *Server) moveSlots(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.SlotsMoveInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Preview {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		quiet(r)
	}
	tenantJSON(s, w, r, p, in.Preview, http.StatusOK, func(tx pgx.Tx) (*governance.SlotsMoveResult, error) {
		return s.gov.MoveSlots(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) cancelSlot(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Slot, error) {
		return s.gov.CancelSlot(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// listElementBookings: le prenotazioni di un elemento (?element=chiave).
func (s *Server) listElementBookings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ref := r.URL.Query().Get("element")
	if ref == "" {
		writeProblem(w, r, http.StatusBadRequest, "request.invalid_param", "manca element: la chiave o l'id dell'elemento")
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.gov.ElementBookings(r.Context(), tx, actorOf(r, p), ref)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) listMeetingBookings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.MeetingBookings, error) {
		return s.gov.MeetingBookings(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) bookWindow(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.BookInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.Booking, error) {
		return s.gov.Book(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) cancelBooking(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Booking, error) {
		return s.gov.CancelBooking(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("booking"), in.Reason)
	})
}

func (s *Server) promiseOutcome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.PromiseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Booking, error) {
		return s.gov.Promise(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("booking"), in)
	})
}

func (s *Server) deliverOutcome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.DeliverInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Booking, error) {
		return s.gov.Deliver(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("booking"), in)
	})
}
