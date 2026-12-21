package grc

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/grc"
	"regia/internal/platform/auth"
)

func (s *Server) grcLivingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/grc/proposals", shared.InTenant(s.grcProposals))
	mux.HandleFunc("POST /api/v1/grc/living/sync", shared.InTenant(s.grcLivingSync))
	mux.HandleFunc("GET /api/v1/grc/controls/{ref}/proposal", shared.InTenant(s.grcProposal))
	mux.HandleFunc("PUT /api/v1/grc/controls/{ref}/proposal/rule", shared.InTenant(s.grcProposalRule))
	mux.HandleFunc("DELETE /api/v1/grc/controls/{ref}/proposal/rule", shared.InTenant(s.grcProposalRuleDelete))
	mux.HandleFunc("POST /api/v1/grc/controls/{ref}/proposal/decision", shared.InTenant(s.grcProposalDecide))
	mux.HandleFunc("GET /api/v1/grc/risks/{ref}/controls", shared.InTenant(s.grcRiskControls))
	mux.HandleFunc("GET /api/v1/grc/mapping/workbench", shared.InTenant(s.grcWorkbench))
	mux.HandleFunc("POST /api/v1/grc/mapping/suggestions", shared.InTenant(s.grcSuggest))
	mux.HandleFunc("POST /api/v1/grc/mapping/bulk", shared.InTenant(s.grcMapBulk))
}

func (s *Server) grcProposals(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.Proposals(r.Context(), tx, shared.ActorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) grcLivingSync(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Control string `json:"control"`
	}
	if r.ContentLength > 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.SyncResult, error) {
		return s.GRC.SyncLiving(r.Context(), tx, shared.ActorOf(r, p), in.Control)
	})
}

func (s *Server) grcProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.Proposal, error) {
		return s.GRC.Proposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) grcProposalRule(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.EffRuleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Proposal, error) {
		return s.GRC.SetEffectivenessRule(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) grcProposalRuleDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Proposal, error) {
		return s.GRC.DeleteEffectivenessRule(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) grcProposalDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.DecideInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Proposal, error) {
		return s.GRC.Decide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) grcRiskControls(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.RiskControlsView, error) {
		return s.GRC.RiskControls(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) grcWorkbench(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.Workbench, error) {
		return s.GRC.Workbench(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) grcSuggest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Requirements []string `json:"requirements"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	// È una lettura fatta in POST: non si avvisano le pagine aperte (events.go).
	shared.Quiet(r)
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.Suggest(r.Context(), tx, shared.ActorOf(r, p), in.Requirements)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) grcMapBulk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.BulkMapInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.ControlView, error) {
		return s.GRC.MapBulk(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}
