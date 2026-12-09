package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
)

// Campagna di demand per esercizio (ondata 5, C11): fasi, scadenze per gruppo, inviti al portale, censimento
// fino al plafond, workshop, chiusura con la baseline. Il servizio sta in internal/modules/demand/campaign*.go.

// Campaigns è il servizio delle campagne (per il lavoro dei solleciti, avviato da serve.go).
func (s *Server) Campaigns() *demand.Campaigns { return s.camp }

func (s *Server) campagnaInit(mux *http.ServeMux) {
	if s.eng == nil || s.portfolio == nil || s.gov == nil { // server senza motore (prove di base)
		return
	}
	s.camp = demand.NewCampaigns(s.eng, s.portfolio, s.gov)
	const base = "/api/v1/demand/campaigns"
	mux.HandleFunc("GET "+base, inTenant(s.campList))
	mux.HandleFunc("POST "+base, inTenant(s.campCreate))
	// La fascia del portale: la vede chiunque.
	mux.HandleFunc("GET "+base+"/current", inTenant(s.campCurrent))
	// Gli esercizi e i campi tra cui scegliere quando si crea una campagna.
	mux.HandleFunc("GET "+base+"/years", inTenant(s.campYears))
	mux.HandleFunc("GET "+base+"/fields", inTenant(s.campFields))
	mux.HandleFunc("GET "+base+"/{id}", inTenant(s.campGet))
	mux.HandleFunc("PATCH "+base+"/{id}", inTenant(s.campUpdate))
	mux.HandleFunc("GET "+base+"/{id}/groups", inTenant(s.campGroups))
	mux.HandleFunc("POST "+base+"/{id}/deadlines", inTenant(s.campSetDeadline))
	mux.HandleFunc("DELETE "+base+"/{id}/deadlines/{deadline}", inTenant(s.campDeleteDeadline))
	mux.HandleFunc("POST "+base+"/{id}/open", inTenant(s.campOpen))
	mux.HandleFunc("POST "+base+"/{id}/invites", inTenant(s.campInvite))
	mux.HandleFunc("DELETE "+base+"/{id}/invites/{member}", inTenant(s.campUninvite))
	mux.HandleFunc("GET "+base+"/{id}/candidates", inTenant(s.campCandidates))
	mux.HandleFunc("POST "+base+"/{id}/candidates", inTenant(s.campAddRequests))
	mux.HandleFunc("DELETE "+base+"/{id}/requests/{ref}", inTenant(s.campRemoveRequest))
	mux.HandleFunc("GET "+base+"/{id}/census", inTenant(s.campCensus))
	mux.HandleFunc("POST "+base+"/{id}/workshop", inTenant(s.campWorkshop))
	mux.HandleFunc("POST "+base+"/{id}/close", inTenant(s.campClose))
	mux.HandleFunc("POST "+base+"/{id}/baseline", inTenant(s.campBaseline))
	mux.HandleFunc("GET "+base+"/{id}/baselines", inTenant(s.campBaselines))
	mux.HandleFunc("GET "+base+"/{id}/baselines/{baseline}", inTenant(s.campBaselineGet))
}

func (s *Server) campList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.camp.List(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) campCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.CreateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.camp.Create(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) campCurrent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		strip, err := s.camp.Current(r.Context(), tx, actorOf(r, p))
		return map[string]any{"campaign": strip}, err
	})
}

func (s *Server) campYears(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.camp.Years(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) campFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.camp.Fields(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) campGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.Detail, error) {
		return s.camp.Detail(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) campUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.UpdateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.camp.Update(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campGroups(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		g, err := s.camp.GroupChoices(r.Context(), tx, a, r.PathValue("id"), "group")
		if err != nil {
			return nil, err
		}
		sg, err := s.camp.GroupChoices(r.Context(), tx, a, r.PathValue("id"), "subgroup")
		return map[string]any{"groups": g, "subgroups": sg}, err
	})
}

func (s *Server) campSetDeadline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.DeadlineInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Deadline, error) {
		return s.camp.SetDeadline(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campDeleteDeadline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.camp.DeleteDeadline(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("deadline"))
	})
}

func (s *Server) campOpen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.camp.Open(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) campInvite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.InviteInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*demand.Invite, error) {
		return s.camp.Invite(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campUninvite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.camp.Uninvite(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("member"))
	})
}

func (s *Server) campCandidates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.camp.Candidates(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) campAddRequests(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Refs []string `json:"refs"`
		All  bool     `json:"all"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		n, err := s.camp.AddRequests(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Refs, in.All)
		return map[string]any{"added": n}, err
	})
}

func (s *Server) campRemoveRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.camp.RemoveRequest(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("ref"))
	})
}

func (s *Server) campCensus(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.Census, error) {
		return s.camp.Census(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) campWorkshop(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.WorkshopInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.WorkshopResult, error) {
		return s.camp.Workshop(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campClose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.CloseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.CloseResult, error) {
		return s.camp.Close(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*demand.Baseline, error) {
		return s.camp.TakeBaseline(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Note)
	})
}

func (s *Server) campBaselines(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.camp.Baselines(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) campBaselineGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.Baseline, error) {
		return s.camp.BaselineDetail(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("baseline"))
	})
}
