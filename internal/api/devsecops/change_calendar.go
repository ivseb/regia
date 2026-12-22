package devsecops

import (
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
)

// Calendario dei change e blocchi dei rilasci condivisi (docs/change-calendar.md).
//
//	GET    /api/v1/changes/calendar?from&to   blocchi, sedute del CAB, change con finestra e conflitti (date AAAA-MM-GG; mese corrente se mancano)
//	GET    /api/v1/change-blackouts          i blocchi condivisi dell'organizzazione
//	POST   /api/v1/change-blackouts          nuovo blocco (chi configura il gate)
//	PUT    /api/v1/change-blackouts/{id}     modifica un blocco
//	DELETE /api/v1/change-blackouts/{id}     toglie un blocco
func (s *Server) changeCalendarRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/changes/calendar", shared.InTenant(s.changeCalendar))
	mux.HandleFunc("GET /api/v1/change-blackouts", shared.InTenant(s.blackoutList))
	mux.HandleFunc("POST /api/v1/change-blackouts", shared.InTenant(s.blackoutCreate))
	mux.HandleFunc("PUT /api/v1/change-blackouts/{id}", shared.InTenant(s.blackoutUpdate))
	mux.HandleFunc("DELETE /api/v1/change-blackouts/{id}", shared.InTenant(s.blackoutDelete))
}

// changeCalendar restituisce il calendario dei change tra le date from e to (AAAA-MM-GG; senza parametri, il
// mese corrente), con i rilasci pianificati e i blocchi che cadono nell'intervallo. L'intervallo va da un
// giorno a un anno; serve il permesso di lettura di DevSecOps.
func (s *Server) changeCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	a := shared.ActorOf(r, p)
	if !a.Has(devsecops.PermRead) {
		shared.WriteProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+devsecops.PermRead, map[string]any{"perm": devsecops.PermRead})
		return
	}
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if from == "" || to == "" {
		now := time.Now().UTC()
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		from, to = first.Format(time.DateOnly), first.AddDate(0, 1, -1).Format(time.DateOnly)
	}
	if _, e := time.Parse(time.DateOnly, from); e != nil {
		shared.WriteProblem(w, r, http.StatusUnprocessableEntity, "validation.invalid_value", "from: data non valida (AAAA-MM-GG)")
		return
	}
	if _, e := time.Parse(time.DateOnly, to); e != nil {
		shared.WriteProblem(w, r, http.StatusUnprocessableEntity, "validation.invalid_value", "to: data non valida (AAAA-MM-GG)")
		return
	}
	if f, _ := time.Parse(time.DateOnly, from); f.After(mustDate(to)) || mustDate(to).Sub(f) > 370*24*time.Hour {
		shared.WriteProblem(w, r, http.StatusUnprocessableEntity, "validation.invalid_value", "l'intervallo va da un giorno a un anno")
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*devsecops.Calendar, error) {
		cal, err := s.DevSecOps.ChangeCalendar(r.Context(), tx, from, to)
		if cal != nil {
			cal.CanPlan = devsecops.CanManageReleases(shared.ActorOf(r, p))
		}
		return cal, err
	})
}

func mustDate(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

// blackoutList elenca i blocchi del calendario dei change (periodi in cui non si rilascia). Serve il permesso
// di lettura di DevSecOps.
func (s *Server) blackoutList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !shared.ActorOf(r, p).Has(devsecops.PermRead) {
			return nil, engine.ErrForbidden
		}
		items, err := devsecops.ListBlackouts(r.Context(), tx, "", "")
		return itemsOut{Items: items}, err
	})
}

// blackoutCreate crea un blocco del calendario dei change e restituisce quello creato (201).
func (s *Server) blackoutCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.BlackoutInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*devsecops.Blackout, error) {
		return devsecops.SaveBlackout(r.Context(), tx, shared.ActorOf(r, p), "", in)
	})
}

// blackoutUpdate modifica un blocco del calendario dei change e restituisce quello aggiornato.
func (s *Server) blackoutUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.BlackoutInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*devsecops.Blackout, error) {
		return devsecops.SaveBlackout(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// blackoutDelete toglie un blocco del calendario dei change; risponde 204 senza corpo.
func (s *Server) blackoutDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, devsecops.DeleteBlackout(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}
