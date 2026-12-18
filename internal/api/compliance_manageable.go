package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops"
	"regia/internal/modules/grc"
	"regia/internal/modules/problems"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
)

// Comandi che mancavano per cambiare ciò che già si vedeva (conformità gestibile): i server sono qui,
// ciascun gruppo accanto al suo tema. Le rotte si registrano tutte da qui.
func (s *Server) manageableComplianceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PATCH /api/v1/architecture/assets/{id}", inTenant(s.setAssetKind))
	mux.HandleFunc("PATCH /api/v1/devsecops/vuln/campaigns/{id}", inTenant(s.vulnUpdateCampaign))
	mux.HandleFunc("DELETE /api/v1/devsecops/vuln/recipes/{id}", inTenant(s.vulnDeleteRecipe))
	mux.HandleFunc("POST /api/v1/regulatory-notifications/{id}/correct", inTenant(s.notificationCorrect))
	mux.HandleFunc("POST /api/v1/regulatory-notifications/{id}/reopen", inTenant(s.notificationReopen))
	mux.HandleFunc("POST /api/v1/problems/work-links", inTenant(s.problemLinkWork))
	mux.HandleFunc("DELETE /api/v1/problems/links/{id}", inTenant(s.problemUnlink))
	mux.HandleFunc("PATCH /api/v1/grc/evidence/{ref}", inTenant(s.grcUpdateEvidence))
	mux.HandleFunc("PATCH /api/v1/grc/audit/engagements/{id}", inTenant(s.auditUpdateEngagement))
	mux.HandleFunc("PATCH /api/v1/grc/audit/requests/{id}", inTenant(s.auditUpdateRequest))
	mux.HandleFunc("PATCH /api/v1/grc/audit/findings/{id}", inTenant(s.auditUpdateFinding))
}

// setAssetKind cambia il tipo di un asset logico (stesso permesso con cui lo si crea).
func (s *Server) setAssetKind(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Kind string `json:"kind"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.arch.SetAssetKind(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Kind)
	})
}

// vulnUpdateCampaign: titolo, scadenza, responsabile di una campagna ancora aperta.
func (s *Server) vulnUpdateCampaign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.CampaignPatch
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.UpdateCampaign(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

// vulnDeleteRecipe toglie una ricetta; risponde con le campagne che la usavano (ora senza).
func (s *Server) vulnDeleteRecipe(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		n, err := s.dso.DeleteRecipe(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return map[string]int{"campaigns": n}, err
	})
}

// notificationCorrect corregge data, protocollo e canale di un invio registrato (motivo obbligatorio).
func (s *Server) notificationCorrect(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.NotificationFix
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.risk.CorrectSubmission(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

// notificationReopen riporta una notifica «non dovuta» tra quelle da fare (motivo obbligatorio).
func (s *Server) notificationReopen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.risk.ReopenNotRequired(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// problemLinkWork collega al problema un lavoro che c'è.
func (s *Server) problemLinkWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in problems.LinkWorkInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*problems.Link, error) {
		return s.prob.LinkWork(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

// problemUnlink toglie il collegamento a un lavoro (il lavoro resta dov'è).
func (s *Server) problemUnlink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.prob.UnlinkWork(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"))
	})
}

// grcUpdateEvidence corregge un'evidenza in bozza o scaduta.
func (s *Server) grcUpdateEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.EvidenceUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.EvidenceView, error) {
		return s.grc.UpdateEvidence(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

// auditUpdateEngagement: titolo, periodo, controlli, applicazioni e nota di un incarico aperto.
func (s *Server) auditUpdateEngagement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.EngagementUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.EngagementDetail, error) {
		return s.grc.UpdateEngagement(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) auditUpdateRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.RequestUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Request, error) {
		return s.grc.UpdateRequest(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) auditUpdateFinding(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.FindingUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Finding, error) {
		return s.grc.UpdateFinding(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}
