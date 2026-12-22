package governance

import (
	"context"
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/governance"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// L'agenda prenotabile degli organi (modulo governance/booking.go e slots.go): un organo
// pubblica finestre, chi porta un progetto, una richiesta o un work package ne prenota una, e dopo la seduta
// l'organo promette e consegna l'esito.
func (s *Server) AgendaInit(mux *http.ServeMux) {
	s.GovernanceService.SetMilestones(s.milestoneOutcome)
	mux.HandleFunc("GET /api/v1/governance/slots", shared.InTenant(s.listSlots))
	mux.HandleFunc("GET /api/v1/governance/bodies/{id}/slots", shared.InTenant(s.listBodySlots))
	mux.HandleFunc("POST /api/v1/governance/bodies/{id}/slots", shared.InTenant(s.publishSlots))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/slot/cancel", shared.InTenant(s.cancelSlot))
	mux.HandleFunc("POST /api/v1/governance/slots/move", shared.InTenant(s.moveSlots))
	mux.HandleFunc("GET /api/v1/governance/bookings", shared.InTenant(s.listElementBookings))
	mux.HandleFunc("GET /api/v1/governance/meetings/{id}/bookings", shared.InTenant(s.listMeetingBookings))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/bookings", shared.InTenant(s.bookWindow))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/bookings/{booking}/cancel", shared.InTenant(s.cancelBooking))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/bookings/{booking}/promise", shared.InTenant(s.promiseOutcome))
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/bookings/{booking}/deliver", shared.InTenant(s.deliverOutcome))
}

// milestoneOutcome crea o sposta la milestone «Esito <organo>» nel piano del progetto. Agisce per conto del
// sistema: chi promette l'esito non pianifica il progetto.
func (s *Server) milestoneOutcome(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, existingID, title string, date time.Time) (string, error) {
	if s.Projects == nil {
		return "", nil
	}
	if existingID != "" {
		return existingID, governance.MoveElementDates(ctx, tx, existingID, date)
	}
	sys := engine.Actor{AccountID: actor.AccountID, MemberID: actor.MemberID, IP: actor.IP, Permissions: []string{"*"}}
	v, err := s.Projects.CreateItem(ctx, tx, sys, projectID, projects.ItemInput{Kind: projects.TypeMilestone, Title: title, Date: date.Format(time.DateOnly)})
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
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", name+" deve essere una data AAAA-MM-GG")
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
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.SlotList, error) {
		return s.GovernanceService.Slots(r.Context(), tx, shared.ActorOf(r, p), q.Get("body"), from, to, q.Get("open") == "1")
	})
}

// listBodySlots elenca le fasce di un organo in un periodo (from e to, AAAA-MM-GG); con open=1 solo quelle ancora libere.
func (s *Server) listBodySlots(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	from, to, ok := slotRange(w, r)
	if !ok {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.SlotList, error) {
		return s.GovernanceService.Slots(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), from, to, r.URL.Query().Get("open") == "1")
	})
}

// publishSlots pubblica le fasce di un organo. Con anteprima non cambia nulla.
func (s *Server) publishSlots(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.SlotsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.Preview {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		shared.Quiet(r)
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.SlotsResult, error) {
		return s.GovernanceService.PublishSlots(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// moveSlots: «Cambia giorno o ora» su una serie di finestre (con preview = true solo l'anteprima).
func (s *Server) moveSlots(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.SlotsMoveInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.Preview {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		shared.Quiet(r)
	}
	shared.TenantJSON(s.State, w, r, p, in.Preview, http.StatusOK, func(tx pgx.Tx) (*governance.SlotsMoveResult, error) {
		return s.GovernanceService.MoveSlots(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// cancelSlot annulla la fascia di una seduta con una motivazione: le prenotazioni decadono.
func (s *Server) cancelSlot(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Slot, error) {
		return s.GovernanceService.CancelSlot(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// listElementBookings: le prenotazioni di un elemento (?element=chiave).
func (s *Server) listElementBookings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ref := r.URL.Query().Get("element")
	if ref == "" {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "manca element: la chiave o l'id dell'elemento")
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[governance.Booking], error) {
		items, err := s.GovernanceService.ElementBookings(r.Context(), tx, shared.ActorOf(r, p), ref)
		return itemsOut[governance.Booking]{items}, err
	})
}

// listMeetingBookings elenca le prenotazioni della fascia di una seduta.
func (s *Server) listMeetingBookings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.MeetingBookings, error) {
		return s.GovernanceService.MeetingBookings(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// bookWindow prenota la fascia di una seduta per un elemento e lo iscrive all'ordine del giorno.
func (s *Server) bookWindow(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.BookInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.Booking, error) {
		return s.GovernanceService.Book(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// cancelBooking annulla una prenotazione prima della seduta, con una motivazione; il punto esce dall'ordine del giorno se non è già deciso.
func (s *Server) cancelBooking(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Booking, error) {
		return s.GovernanceService.CancelBooking(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("booking"), in.Reason)
	})
}

// promiseOutcome dichiara entro quando l'organo darà l'esito di una prenotazione; si può correggere finché l'esito non è consegnato.
func (s *Server) promiseOutcome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.PromiseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Booking, error) {
		return s.GovernanceService.Promise(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("booking"), in)
	})
}

// deliverOutcome consegna l'esito di una prenotazione e ne chiude la scadenza; se arriva dopo la data promessa resta segnato come in ritardo.
func (s *Server) deliverOutcome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.DeliverInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Booking, error) {
		return s.GovernanceService.Deliver(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("booking"), in)
	})
}
