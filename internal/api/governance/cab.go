package governance

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/governance"
	"regia/internal/platform/auth"
)

// Modelli di change standard e CAB: il catalogo dei modelli, l'anteprima della condizione, la
// proposta di revoca e la composizione dell'ordine del giorno. L'approvazione del modello passa dalle
// transizioni e dalle approvazioni generiche degli elementi.
func (s *Server) CabInit(mux *http.ServeMux) {
	s.cabScopeRoutes(mux)
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/compose", shared.InTenant(s.composeMeeting))
	if s.Engine == nil { // server senza motore (prove di base): niente modelli
		return
	}
	s.ChangeModel = changemodel.Register(s.Engine, s.Approvals, s.GovernanceService)
	if s.Risk != nil {
		s.Risk.UseChangeModels(s.ChangeModel)
	}
	if s.Change != nil {
		s.Change.ConnectModels()
	}
	mux.HandleFunc("GET /api/v1/change-models", shared.InTenant(s.listChangeModels))
	mux.HandleFunc("POST /api/v1/change-models", shared.InTenant(s.createChangeModel))
	mux.HandleFunc("POST /api/v1/change-models/preview", shared.InTenant(s.previewChangeModel))
	mux.HandleFunc("GET /api/v1/change-models/{ref}", shared.InTenant(s.getChangeModel))
	mux.HandleFunc("PATCH /api/v1/change-models/{ref}", shared.InTenant(s.updateChangeModel))
	mux.HandleFunc("POST /api/v1/change-models/{ref}/revocation", shared.InTenant(s.revokeChangeModel))
}

// listChangeModels elenca i modelli di change con le loro condizioni e il loro stato. Può aggiornare i dati: al primo uso prepara il tipo e segna come scaduti i modelli la cui data è passata.
func (s *Server) listChangeModels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Non è di sola lettura: al primo uso prepara il tipo e mette in «Scaduto» i modelli la cui data è passata.
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (itemsOut[changemodel.ModelView], error) {
		items, err := s.ChangeModel.List(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOut[changemodel.ModelView]{items}, err
	})
}

// createChangeModel crea un modello di change.
func (s *Server) createChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in changemodel.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*changemodel.ModelView, error) {
		return s.ChangeModel.Create(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// getChangeModel restituisce un modello di change.
func (s *Server) getChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*changemodel.ModelView, error) {
		return s.ChangeModel.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// updateChangeModel modifica la definizione di un modello di change.
func (s *Server) updateChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in changemodel.DefinitionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*changemodel.ModelView, error) {
		return s.ChangeModel.Update(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// previewChangeModel mostra quali elementi rispondono a una condizione di modello, sul tipo indicato (predefinito: change), senza salvare nulla.
func (s *Server) previewChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Condition string `json:"condition"`
		// Type: il tipo su cui valutare (predefinito i change).
		Type string `json:"type"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*changemodel.Preview, error) {
		return s.ChangeModel.PreviewCondition(r.Context(), tx, shared.ActorOf(r, p), in.Condition, in.Type)
	})
}

// revokeChangeModel propone la revoca di un modello di change; la motivazione è obbligatoria.
func (s *Server) revokeChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*changemodel.ModelView, error) {
		return s.ChangeModel.RevokeProposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Reason)
	})
}

// composeMeeting ricompone l'ordine del giorno della seduta (idempotente).
func (s *Server) composeMeeting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.ComposeAgenda(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}
