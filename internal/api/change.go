package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/change"
	"regia/internal/platform/auth"
)

// Change di esercizio come elemento con processo (docs/change.md): registrare un change, leggerne la scheda,
// registrare le verifiche dopo il rilascio. Tutto il resto (fasi, campi, ruoli, commenti, approvazioni)
// passa dalle route generiche degli elementi: il change è un elemento di tipo «change».
//
//	POST /api/v1/changes                       registra un change {title, class, applications, window_start, window_end, number, fields}
//	GET  /api/v1/changes/{ref}                 scheda: fascicolo, rilasci collegati, verifiche
//	GET  /api/v1/changes/{ref}/verifications   verifiche dopo il rilascio
//	PUT  /api/v1/changes/{ref}/verifications   {"items": [{"id", "outcome", "note"} | {"item"} | {"id", "remove": true}]}
//	PUT  /api/v1/changes/{ref}/plan            {"window_start", "window_end", "rollback"}: finestra e piano di rollback (L24)
//	PUT  /api/v1/changes/{ref}/applications    {"add": [...], "remove": [...]}: applicazioni toccate (finché il change non è chiuso)
//	GET  /api/v1/changes/settings              elenco di partenza delle verifiche
//	PUT  /api/v1/changes/settings              {"verification_template": [...]} (amministratore)

func (s *Server) changeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/changes/{ref}/review", inTenant(s.chgReview))
	mux.HandleFunc("POST /api/v1/changes", inTenant(s.chgCreate))
	mux.HandleFunc("GET /api/v1/changes/settings", inTenant(s.chgSettings))
	mux.HandleFunc("PUT /api/v1/changes/settings", inTenant(s.chgSaveSettings))
	mux.HandleFunc("GET /api/v1/changes/{ref}", inTenant(s.chgView))
	mux.HandleFunc("GET /api/v1/changes/{ref}/verifications", inTenant(s.chgVerifications))
	mux.HandleFunc("PUT /api/v1/changes/{ref}/verifications", inTenant(s.chgSaveVerifications))
	mux.HandleFunc("PUT /api/v1/changes/{ref}/plan", inTenant(s.chgSavePlan))
	mux.HandleFunc("PUT /api/v1/changes/{ref}/applications", inTenant(s.chgSaveApplications))
}

func (s *Server) chgReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.ReviewInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.chg == nil {
			return nil, engine.ErrNotFound
		}
		return s.chg.Review(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

// chgSaveApplications aggiunge e toglie le applicazioni toccate dal change: {"add": [...], "remove": [...]}.
func (s *Server) chgSaveApplications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.ApplicationsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.chg == nil {
			return nil, engine.ErrNotFound
		}
		return s.chg.SetApplications(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

// chgSavePlan scrive finestra e strategia di rollback (L24): {"window_start", "window_end", "rollback"}.
func (s *Server) chgSavePlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.PlanInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.chg == nil {
			return nil, engine.ErrNotFound
		}
		return s.chg.SetPlan(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) chgCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.CreateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.chg == nil {
			return nil, engine.ErrNotFound
		}
		return s.chg.Create(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) chgView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.chg == nil {
			return nil, engine.ErrNotFound
		}
		return s.chg.View(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) chgVerifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.chg == nil {
			return nil, engine.ErrNotFound
		}
		return s.chg.Verifications(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) chgSaveVerifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []change.VerificationInput `json:"items"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.chg == nil {
			return nil, engine.ErrNotFound
		}
		return s.chg.SaveVerifications(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Items)
	})
}

func (s *Server) chgSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Legge e, se serve, prepara il tipo: quindi in scrittura.
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.chg == nil {
			return nil, engine.ErrNotFound
		}
		return s.chg.GetSettings(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) chgSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in change.Settings
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.chg == nil {
			return nil, engine.ErrNotFound
		}
		return s.chg.SaveSettings(r.Context(), tx, actorOf(r, p), in)
	})
}
