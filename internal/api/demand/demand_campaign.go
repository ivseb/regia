package demand

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
)

// CampagnaInit attiva le campagne di raccolta delle richieste solo quando sono disponibili il motore e i servizi di portafoglio e governo.
func (s *Server) CampagnaInit(mux *http.ServeMux) {
	if s.Engine == nil || s.Portfolio == nil || s.GovernanceService == nil { // server senza motore (prove di base)
		return
	}
	s.DemandCampaigns = demand.NewCampaigns(s.Engine, s.Portfolio, s.GovernanceService)
	const base = "/api/v1/demand/campaigns"
	mux.HandleFunc("GET "+base, shared.InTenant(s.campList))
	mux.HandleFunc("POST "+base, shared.InTenant(s.campCreate))
	// La fascia del portale: la vede chiunque.
	mux.HandleFunc("GET "+base+"/current", shared.InTenant(s.campCurrent))
	// Gli esercizi e i campi tra cui scegliere quando si crea una campagna.
	mux.HandleFunc("GET "+base+"/years", shared.InTenant(s.campYears))
	mux.HandleFunc("GET "+base+"/fields", shared.InTenant(s.campFields))
	mux.HandleFunc("GET "+base+"/{id}", shared.InTenant(s.campGet))
	mux.HandleFunc("PATCH "+base+"/{id}", shared.InTenant(s.campUpdate))
	mux.HandleFunc("GET "+base+"/{id}/groups", shared.InTenant(s.campGroups))
	mux.HandleFunc("POST "+base+"/{id}/deadlines", shared.InTenant(s.campSetDeadline))
	mux.HandleFunc("DELETE "+base+"/{id}/deadlines/{deadline}", shared.InTenant(s.campDeleteDeadline))
	mux.HandleFunc("POST "+base+"/{id}/open", shared.InTenant(s.campOpen))
	mux.HandleFunc("POST "+base+"/{id}/invites", shared.InTenant(s.campInvite))
	mux.HandleFunc("DELETE "+base+"/{id}/invites/{member}", shared.InTenant(s.campUninvite))
	mux.HandleFunc("GET "+base+"/{id}/candidates", shared.InTenant(s.campCandidates))
	mux.HandleFunc("POST "+base+"/{id}/candidates", shared.InTenant(s.campAddRequests))
	mux.HandleFunc("DELETE "+base+"/{id}/requests/{ref}", shared.InTenant(s.campRemoveRequest))
	mux.HandleFunc("GET "+base+"/{id}/census", shared.InTenant(s.campCensus))
	mux.HandleFunc("POST "+base+"/{id}/workshop", shared.InTenant(s.campWorkshop))
	mux.HandleFunc("POST "+base+"/{id}/close", shared.InTenant(s.campClose))
	mux.HandleFunc("POST "+base+"/{id}/baseline", shared.InTenant(s.campBaseline))
	mux.HandleFunc("GET "+base+"/{id}/baselines", shared.InTenant(s.campBaselines))
	mux.HandleFunc("GET "+base+"/{id}/baselines/{baseline}", shared.InTenant(s.campBaselineGet))
}

func (s *Server) campList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[*demand.Campaign], error) {
		items, err := s.DemandCampaigns.List(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOut[*demand.Campaign]{Items: items}, err
	})
}

func (s *Server) campCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.DemandCampaigns.Create(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) campCurrent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (currentCampaignOut, error) {
		strip, err := s.DemandCampaigns.Current(r.Context(), tx, shared.ActorOf(r, p))
		return currentCampaignOut{Campaign: strip}, err
	})
}

func (s *Server) campYears(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[demand.Year], error) {
		items, err := s.DemandCampaigns.Years(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOut[demand.Year]{Items: items}, err
	})
}

func (s *Server) campFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[demand.FieldChoice], error) {
		items, err := s.DemandCampaigns.Fields(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOut[demand.FieldChoice]{Items: items}, err
	})
}

func (s *Server) campGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.Detail, error) {
		return s.DemandCampaigns.Detail(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) campUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.UpdateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.DemandCampaigns.Update(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campGroups(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (campaignGroupsOut, error) {
		a := shared.ActorOf(r, p)
		g, err := s.DemandCampaigns.GroupChoices(r.Context(), tx, a, r.PathValue("id"), "group")
		if err != nil {
			return campaignGroupsOut{}, err
		}
		sg, err := s.DemandCampaigns.GroupChoices(r.Context(), tx, a, r.PathValue("id"), "subgroup")
		return campaignGroupsOut{Groups: g, Subgroups: sg}, err
	})
}

func (s *Server) campSetDeadline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.DeadlineInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Deadline, error) {
		return s.DemandCampaigns.SetDeadline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campDeleteDeadline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.DemandCampaigns.DeleteDeadline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("deadline"))
	})
}

func (s *Server) campOpen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.DemandCampaigns.Open(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) campInvite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.InviteInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*demand.Invite, error) {
		return s.DemandCampaigns.Invite(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campUninvite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.DemandCampaigns.Uninvite(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("member"))
	})
}

func (s *Server) campCandidates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[demand.Candidate], error) {
		items, err := s.DemandCampaigns.Candidates(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return itemsOut[demand.Candidate]{Items: items}, err
	})
}

func (s *Server) campAddRequests(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in campaignAddRequestsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (campaignAddRequestsOut, error) {
		n, err := s.DemandCampaigns.AddRequests(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Refs, in.All)
		return campaignAddRequestsOut{Added: n}, err
	})
}

func (s *Server) campRemoveRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.DemandCampaigns.RemoveRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("ref"))
	})
}

func (s *Server) campCensus(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.Census, error) {
		return s.DemandCampaigns.Census(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) campWorkshop(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.WorkshopInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.WorkshopResult, error) {
		return s.DemandCampaigns.Workshop(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campClose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.CloseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.CloseResult, error) {
		return s.DemandCampaigns.Close(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) campBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in campaignBaselineInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*demand.Baseline, error) {
		return s.DemandCampaigns.TakeBaseline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

func (s *Server) campBaselines(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[demand.Baseline], error) {
		items, err := s.DemandCampaigns.Baselines(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return itemsOut[demand.Baseline]{Items: items}, err
	})
}

func (s *Server) campBaselineGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.Baseline, error) {
		return s.DemandCampaigns.BaselineDetail(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("baseline"))
	})
}
