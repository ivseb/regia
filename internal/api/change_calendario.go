package api

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
)

// Calendario dei change e blocchi dei rilasci condivisi (docs/change-calendario.md).
//
//	GET    /api/v1/changes/calendar?from&to   blocchi, sedute del CAB, change con finestra e conflitti (date AAAA-MM-GG; mese corrente se mancano)
//	GET    /api/v1/change-blackouts          i blocchi condivisi dell'organizzazione
//	POST   /api/v1/change-blackouts          nuovo blocco (chi configura il gate)
//	PUT    /api/v1/change-blackouts/{id}     modifica un blocco
//	DELETE /api/v1/change-blackouts/{id}     toglie un blocco
func (s *Server) changeCalendarRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/changes/calendar", inTenant(s.changeCalendar))
	mux.HandleFunc("GET /api/v1/change-blackouts", inTenant(s.blackoutList))
	mux.HandleFunc("POST /api/v1/change-blackouts", inTenant(s.blackoutCreate))
	mux.HandleFunc("PUT /api/v1/change-blackouts/{id}", inTenant(s.blackoutUpdate))
	mux.HandleFunc("DELETE /api/v1/change-blackouts/{id}", inTenant(s.blackoutDelete))
}

func (s *Server) changeCalendar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	a := actorOf(r, p)
	if !a.Has(devsecops.PermRead) {
		writeProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+devsecops.PermRead, map[string]any{"perm": devsecops.PermRead})
		return
	}
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if from == "" || to == "" {
		now := time.Now().UTC()
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		from, to = first.Format(time.DateOnly), first.AddDate(0, 1, -1).Format(time.DateOnly)
	}
	if _, e := time.Parse(time.DateOnly, from); e != nil {
		writeProblem(w, r, http.StatusUnprocessableEntity, "validation.invalid_value", "from: data non valida (AAAA-MM-GG)")
		return
	}
	if _, e := time.Parse(time.DateOnly, to); e != nil {
		writeProblem(w, r, http.StatusUnprocessableEntity, "validation.invalid_value", "to: data non valida (AAAA-MM-GG)")
		return
	}
	if f, _ := time.Parse(time.DateOnly, from); f.After(mustDate(to)) || mustDate(to).Sub(f) > 370*24*time.Hour {
		writeProblem(w, r, http.StatusUnprocessableEntity, "validation.invalid_value", "l'intervallo va da un giorno a un anno")
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*devsecops.Calendar, error) {
		cal, err := s.dso.ChangeCalendar(r.Context(), tx, from, to)
		if cal != nil {
			cal.CanPlan = devsecops.CanManageReleases(actorOf(r, p))
		}
		return cal, err
	})
}

func mustDate(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

func (s *Server) blackoutList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !actorOf(r, p).Has(devsecops.PermRead) {
			return nil, engine.ErrForbidden
		}
		items, err := devsecops.ListBlackouts(r.Context(), tx, "", "")
		return map[string]any{"items": items}, err
	})
}

func (s *Server) blackoutCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.BlackoutInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*devsecops.Blackout, error) {
		return devsecops.SaveBlackout(r.Context(), tx, actorOf(r, p), "", in)
	})
}

func (s *Server) blackoutUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.BlackoutInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*devsecops.Blackout, error) {
		return devsecops.SaveBlackout(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) blackoutDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, devsecops.DeleteBlackout(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}
