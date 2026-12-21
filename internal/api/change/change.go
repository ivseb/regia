package change

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/change"
	"regia/internal/platform/auth"
)

func (s *Server) changeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/changes/{ref}/review", shared.InTenant(s.chgReview))
	mux.HandleFunc("POST /api/v1/changes", shared.InTenant(s.chgCreate))
	mux.HandleFunc("GET /api/v1/changes/settings", shared.InTenant(s.chgSettings))
	mux.HandleFunc("PUT /api/v1/changes/settings", shared.InTenant(s.chgSaveSettings))
	mux.HandleFunc("GET /api/v1/changes/{ref}", shared.InTenant(s.chgView))
	mux.HandleFunc("GET /api/v1/changes/{ref}/verifications", shared.InTenant(s.chgVerifications))
	mux.HandleFunc("PUT /api/v1/changes/{ref}/verifications", shared.InTenant(s.chgSaveVerifications))
	mux.HandleFunc("PUT /api/v1/changes/{ref}/plan", shared.InTenant(s.chgSavePlan))
	mux.HandleFunc("PUT /api/v1/changes/{ref}/applications", shared.InTenant(s.chgSaveApplications))
}

func (s *Server) chgReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.ReviewInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.Review(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// chgSaveApplications aggiunge e toglie le applicazioni toccate dal change: {"add": [...], "remove": [...]}.
func (s *Server) chgSaveApplications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.ApplicationsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.SetApplications(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// chgSavePlan scrive finestra e strategia di rollback: {"window_start", "window_end", "rollback"}.
func (s *Server) chgSavePlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.PlanInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.SetPlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) chgCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.Create(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) chgView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.View(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) chgVerifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.Verifications(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) chgSaveVerifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []change.VerificationInput `json:"items"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.SaveVerifications(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Items)
	})
}

func (s *Server) chgSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Legge e, se serve, prepara il tipo: quindi in scrittura.
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.GetSettings(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) chgSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.Settings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.SaveSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}
