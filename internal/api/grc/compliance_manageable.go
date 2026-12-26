package grc

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/grc"
	"regia/internal/modules/problems"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
)

// Comandi che mancavano per cambiare ciò che già si vedeva (conformità gestibile): i server sono qui,
// ciascun gruppo accanto al suo tema. Le rotte si registrano tutte da qui.
func (s *Server) manageableComplianceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PATCH /api/v1/architecture/assets/{id}", shared.InTenant(s.updateAsset))
	mux.HandleFunc("PATCH /api/v1/devsecops/vuln/campaigns/{id}", shared.InTenant(s.vulnUpdateCampaign))
	mux.HandleFunc("DELETE /api/v1/devsecops/vuln/recipes/{id}", shared.InTenant(s.vulnDeleteRecipe))
	mux.HandleFunc("POST /api/v1/regulatory-notifications/{id}/correct", shared.InTenant(s.notificationCorrect))
	mux.HandleFunc("POST /api/v1/regulatory-notifications/{id}/reopen", shared.InTenant(s.notificationReopen))
	mux.HandleFunc("POST /api/v1/problems/work-links", shared.InTenant(s.problemLinkWork))
	mux.HandleFunc("DELETE /api/v1/problems/links/{id}", shared.InTenant(s.problemUnlink))
	mux.HandleFunc("PATCH /api/v1/grc/evidence/{ref}", shared.InTenant(s.grcUpdateEvidence))
	mux.HandleFunc("PATCH /api/v1/grc/audit/engagements/{id}", shared.InTenant(s.auditUpdateEngagement))
	mux.HandleFunc("PATCH /api/v1/grc/audit/requests/{id}", shared.InTenant(s.auditUpdateRequest))
	mux.HandleFunc("PATCH /api/v1/grc/audit/findings/{id}", shared.InTenant(s.auditUpdateFinding))
}

// updateAsset cambia il tipo di un asset logico o l'unità che ne risponde (stesso permesso con cui lo si crea).
func (s *Server) updateAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.AssetPatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.UpdateAsset(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// vulnUpdateCampaign: titolo, scadenza, responsabile di una campagna ancora aperta.
func (s *Server) vulnUpdateCampaign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.CampaignPatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.UpdateCampaign(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// vulnDeleteRecipe toglie una ricetta; risponde con le campagne che la usavano (ora senza).
func (s *Server) vulnDeleteRecipe(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		n, err := s.DevSecOps.DeleteRecipe(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return recipeDeleted{Campaigns: n}, err
	})
}

// notificationCorrect corregge data, protocollo e canale di un invio registrato (motivo obbligatorio).
func (s *Server) notificationCorrect(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.NotificationFix
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.Risk.CorrectSubmission(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// notificationReopen riporta una notifica «non dovuta» tra quelle da fare (motivo obbligatorio).
func (s *Server) notificationReopen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.Risk.ReopenNotRequired(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// problemLinkWork collega al problema un lavoro che c'è.
func (s *Server) problemLinkWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in problems.LinkWorkInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*problems.Link, error) {
		return s.Problems.LinkWork(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// problemUnlink toglie il collegamento a un lavoro (il lavoro resta dov'è).
func (s *Server) problemUnlink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Problems.UnlinkWork(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// grcUpdateEvidence corregge un'evidenza in bozza o scaduta.
func (s *Server) grcUpdateEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.EvidenceUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.EvidenceView, error) {
		return s.GRC.UpdateEvidence(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// auditUpdateEngagement: titolo, periodo, controlli, applicazioni e nota di un incarico aperto.
func (s *Server) auditUpdateEngagement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.EngagementUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.EngagementDetail, error) {
		return s.GRC.UpdateEngagement(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// auditUpdateRequest modifica una richiesta di audit.
func (s *Server) auditUpdateRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.RequestUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Request, error) {
		return s.GRC.UpdateRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// auditUpdateFinding modifica un rilievo di audit.
func (s *Server) auditUpdateFinding(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.FindingUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Finding, error) {
		return s.GRC.UpdateFinding(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}
