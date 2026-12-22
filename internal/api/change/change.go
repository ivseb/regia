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

// chgReview riapre la preparazione di un change già autorizzato con una nuova decisione motivata, senza riutilizzare la firma.
// Solo chi amministra l'organizzazione può farlo.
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

// chgSaveApplications aggiunge e toglie le applicazioni toccate da un change (campi add e remove).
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

// chgSavePlan scrive la finestra di intervento e la strategia di rollback di un change.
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

// chgCreate registra un change: l'elemento parte in «Registrato», con la riga nell'anagrafica dei rilasci e le relazioni verso le applicazioni.
// Chi lo crea ne diventa il change manager.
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

// chgView restituisce la scheda di un change, per chiave, identificativo o numero dell'anagrafica.
func (s *Server) chgView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.View(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// chgVerifications restituisce le verifiche di un change.
func (s *Server) chgVerifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.Verifications(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// chgSaveVerifications aggiorna le voci delle verifiche di un change mentre è in osservazione.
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

// chgSettings restituisce l'elenco di partenza delle verifiche dei change dell'organizzazione.
func (s *Server) chgSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Legge e, se serve, prepara il tipo: quindi in scrittura.
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.Change == nil {
			return nil, engine.ErrNotFound
		}
		return s.Change.GetSettings(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// chgSaveSettings salva l'elenco di partenza delle verifiche; solo chi amministra l'organizzazione.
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
