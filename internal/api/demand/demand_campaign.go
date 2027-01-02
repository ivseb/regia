package demand

import (
	"context"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/funds"
	"regia/internal/platform/auth"
)

// CampagnaInit attiva le campagne di raccolta delle richieste solo quando sono disponibili il motore e i servizi di portafoglio e governo.
func (s *Server) CampagnaInit(mux *http.ServeMux) {
	if s.Engine == nil || s.Portfolio == nil || s.GovernanceService == nil { // server senza motore (prove di base)
		return
	}
	s.DemandCampaigns = demand.NewCampaigns(s.Engine, s.Portfolio, s.GovernanceService)
	if s.Finance != nil {
		s.Finance.WaitsFor, s.Finance.DecidedBy, s.Finance.EstimateBehind = budgetWaits, budgetDecided, budgetEstimate
		s.Finance.OnSpend = funds.NoteBeyondUnlocked
		s.DemandCampaigns.SetDraft = s.Finance.ResizeDraft
		s.DemandCampaigns.ApproveBudget = func(ctx context.Context, tx pgx.Tx, actor engine.Actor, in demand.CampaignGrant) error {
			return s.Finance.ApproveInCampaign(ctx, tx, actor, finance.CampaignAmount(in))
		}
	}
	if s.Approvals != nil {
		s.DemandCampaigns.UseApprovals(s.Approvals)
	}
	const base = "/api/v1/demand/campaigns"
	mux.HandleFunc("GET "+base, shared.InTenant(s.campList))
	mux.HandleFunc("POST "+base, shared.InTenant(s.campCreate))
	// La fascia del portale: la vede chiunque.
	mux.HandleFunc("GET "+base+"/current", shared.InTenant(s.campCurrent))
	// Gli esercizi e i campi tra cui scegliere quando si crea una campagna.
	mux.HandleFunc("GET "+base+"/years", shared.InTenant(s.campYears))
	mux.HandleFunc("GET "+base+"/fields", shared.InTenant(s.campFields))
	mux.HandleFunc("GET "+base+"/funds", shared.InTenant(s.campFunds))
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
	mux.HandleFunc("PUT "+base+"/{id}/proposals/{element}", shared.InTenant(s.campSetProposal))
	mux.HandleFunc("POST "+base+"/{id}/workshop", shared.InTenant(s.campWorkshop))
	mux.HandleFunc("POST "+base+"/{id}/close", shared.InTenant(s.campClose))
	mux.HandleFunc("POST "+base+"/{id}/reopen", shared.InTenant(s.campReopen))
	// Una sola approvazione per tutte le richieste dentro: chi può decidere, la richiesta, e l'elenco per chi decide.
	mux.HandleFunc("GET "+base+"/{id}/approval", shared.InTenant(s.campApprovalChoices))
	mux.HandleFunc("POST "+base+"/{id}/approval", shared.InTenant(s.campAskApproval))
	mux.HandleFunc("GET /api/v1/approvals/steps/{id}/campaign", shared.InTenant(s.approvalStepCampaign))
	mux.HandleFunc("POST "+base+"/{id}/baseline", shared.InTenant(s.campBaseline))
	mux.HandleFunc("GET "+base+"/{id}/baselines", shared.InTenant(s.campBaselines))
	mux.HandleFunc("GET "+base+"/{id}/baselines/{baseline}", shared.InTenant(s.campBaselineGet))
}

// budgetWaits collega la regola delle campagne sui budget al modulo della finanza, che non conosce le campagne.
func budgetWaits(ctx context.Context, tx pgx.Tx, elementID, fiscalYearID string) (*finance.Waiting, error) {
	h, err := demand.HoldingBudget(ctx, tx, elementID, fiscalYearID)
	if err != nil || h == nil {
		return nil, err
	}
	return &finance.Waiting{CampaignID: h.ID, Campaign: h.Title, FundID: h.FundID, OthersCents: h.OthersCents, InApproval: h.InApproval}, nil
}

// budgetDecided porta alla finanza ciò che una campagna chiusa ha deciso per una richiesta.
func budgetDecided(ctx context.Context, tx pgx.Tx, elementID, fiscalYearID string) (*finance.Decided, error) {
	d, err := demand.DecidedFor(ctx, tx, elementID, fiscalYearID)
	if err != nil || d == nil {
		return nil, err
	}
	return &finance.Decided{CampaignID: d.CampaignID, Campaign: d.Campaign, FundID: d.FundID, Inside: d.Inside, AmountCents: d.AmountCents, LaterCents: d.LaterCents,
		AskedCents: d.AskedCents, Note: d.Note, Approved: d.ApprovedNote != "", ApprovedNote: d.ApprovedNote, ApprovedBy: d.ApprovedBy}, nil
}

func budgetEstimate(ctx context.Context, tx pgx.Tx, elementID string, cents int64) (*finance.EstimateBehind, error) {
	b, err := demand.BasisFor(ctx, tx, elementID, cents)
	if err != nil || b == nil {
		return nil, err
	}
	out := &finance.EstimateBehind{LowCents: b.LowCents, HighCents: b.HighCents, Check: b.Check, VerifiedBy: b.VerifiedBy, BelowMin: b.BelowMin}
	if p := b.Proposal; p != nil {
		out.Objection = &finance.Objection{By: p.By, LowCents: p.Low, HighCents: p.High, Reason: p.Reason, Same: p.Same, Declined: p.Declined, DeclinedBy: p.DeclinedBy}
	}
	return out, nil
}

// campList elenca le campagne di demand dell'organizzazione.
func (s *Server) campList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[*demand.Campaign], error) {
		items, err := s.DemandCampaigns.List(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOut[*demand.Campaign]{Items: items}, err
	})
}

// campCreate crea una campagna di demand per un esercizio.
func (s *Server) campCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.DemandCampaigns.Create(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// campCurrent restituisce la fascia della campagna aperta per chi chiama (vuota se non ce n'è).
func (s *Server) campCurrent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (currentCampaignOut, error) {
		strip, err := s.DemandCampaigns.Current(r.Context(), tx, shared.ActorOf(r, p))
		return currentCampaignOut{Campaign: strip}, err
	})
}

// campYears elenca gli esercizi con il plafond e la campagna che hanno già.
func (s *Server) campYears(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[demand.Year], error) {
		items, err := s.DemandCampaigns.Years(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOut[demand.Year]{Items: items}, err
	})
}

// campFields elenca i campi a valore singolo della richiesta con cui si può raggruppare la campagna.
func (s *Server) campFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[demand.FieldChoice], error) {
		items, err := s.DemandCampaigns.Fields(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOut[demand.FieldChoice]{Items: items}, err
	})
}

// campGet restituisce il dettaglio di una campagna: fasi, scadenze, inviti e richieste.
func (s *Server) campGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.Detail, error) {
		return s.DemandCampaigns.Detail(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// campUpdate cambia titolo, campi di raggruppamento, nota e fasi di una campagna non chiusa.
func (s *Server) campUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.UpdateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.DemandCampaigns.Update(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// campGroups elenca i valori tra cui scegliere il gruppo e il sottogruppo di un invito o di una scadenza.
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

// campSetDeadline imposta la scadenza di un gruppo per una fase della campagna.
func (s *Server) campSetDeadline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.DeadlineInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Deadline, error) {
		return s.DemandCampaigns.SetDeadline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// campDeleteDeadline toglie la scadenza di un gruppo dalla campagna.
func (s *Server) campDeleteDeadline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.DemandCampaigns.DeleteDeadline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("deadline"))
	})
}

// campOpen apre la campagna e avvisa le persone invitate.
func (s *Server) campOpen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.DemandCampaigns.Open(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// campInvite invita una persona del business a proporre richieste per il suo gruppo.
func (s *Server) campInvite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.InviteInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*demand.Invite, error) {
		return s.DemandCampaigns.Invite(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// campUninvite toglie l'invito di una persona alla campagna.
func (s *Server) campUninvite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.DemandCampaigns.Uninvite(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("member"))
	})
}

// campCandidates elenca le richieste vive che si possono aggiungere alla campagna o spostarvi da un'altra.
func (s *Server) campCandidates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[demand.Candidate], error) {
		items, err := s.DemandCampaigns.Candidates(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return itemsOut[demand.Candidate]{Items: items}, err
	})
}

// campAddRequests aggiunge alla campagna le richieste indicate, o tutte le candidate, e dice quante sono entrate.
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

// campRemoveRequest toglie una richiesta dalla campagna.
func (s *Server) campRemoveRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.DemandCampaigns.RemoveRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("ref"))
	})
}

// campCensus restituisce il censimento: le richieste in graduatoria, la linea del plafond e le richieste senza stima.
func (s *Server) campCensus(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.Census, error) {
		return s.DemandCampaigns.Census(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// campFunds elenca i fondi per i progetti per cui le richieste di una campagna possono competere.
func (s *Server) campFunds(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[demand.FundChoice], error) {
		items, err := s.DemandCampaigns.Funds(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOut[demand.FundChoice]{Items: items}, err
	})
}

// campSetProposal cambia quanto si propone di dare a una richiesta in gara e restituisce il censimento aggiornato.
func (s *Server) campSetProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.ProposalInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Census, error) {
		return s.DemandCampaigns.SetProposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("element"), in)
	})
}

// campWorkshop porta all'ordine del giorno di una seduta le richieste di un gruppo, come punti per informazione.
func (s *Server) campWorkshop(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.WorkshopInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.WorkshopResult, error) {
		return s.DemandCampaigns.Workshop(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// campClose chiude la campagna scrivendo la baseline del portafoglio.
func (s *Server) campClose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.CloseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.CloseResult, error) {
		return s.DemandCampaigns.Close(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// campReopen riapre una campagna chiusa, con il motivo, finché nessun budget deciso lì è andato in approvazione.
func (s *Server) campReopen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.ReopenInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.DemandCampaigns.Reopen(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// campApprovalChoices dice chi può decidere la campagna tutta insieme e in quale fase passerebbero le richieste.
func (s *Server) campApprovalChoices(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.ApprovalChoices, error) {
		return s.DemandCampaigns.ApprovalChoices(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// campAskApproval chiede una sola approvazione per tutte le richieste dentro una campagna chiusa.
func (s *Server) campAskApproval(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.ApprovalInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*demand.Campaign, error) {
		return s.DemandCampaigns.AskApproval(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// approvalStepCampaign restituisce le richieste che si approvano con una campagna, a chi decide il passo, l'ha deciso o l'ha
// chiesto: non servono altri permessi. Risponde 404 se il passo non riguarda una campagna.
func (s *Server) approvalStepCampaign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.ApprovalReview, error) {
		request, subject, ok, err := s.Approvals.StepRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		switch {
		case err != nil:
			return nil, err
		case !ok:
			return nil, engine.ErrForbidden
		case subject != approval.SubjectCampaign:
			return nil, engine.ErrNotFound
		}
		return s.DemandCampaigns.ForApproval(r.Context(), tx, request)
	})
}

// campBaseline scrive una baseline nuova del portafoglio; le precedenti restano come sono.
func (s *Server) campBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in campaignBaselineInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*demand.Baseline, error) {
		return s.DemandCampaigns.TakeBaseline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

// campBaselines elenca le baseline del portafoglio scritte per la campagna.
func (s *Server) campBaselines(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[demand.Baseline], error) {
		items, err := s.DemandCampaigns.Baselines(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return itemsOut[demand.Baseline]{Items: items}, err
	})
}

// campBaselineGet restituisce una baseline del portafoglio con la fotografia del censimento.
func (s *Server) campBaselineGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*demand.Baseline, error) {
		return s.DemandCampaigns.BaselineDetail(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("baseline"))
	})
}
