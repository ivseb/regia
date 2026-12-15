package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/changemodel"
	"regia/internal/modules/governance"
	"regia/internal/platform/auth"
)

// Modelli di change standard e CAB (ondata 3, C7): il catalogo dei modelli, l'anteprima della condizione, la
// proposta di revoca e la composizione dell'ordine del giorno. L'approvazione del modello passa dalle
// transizioni e dalle approvazioni generiche degli elementi.
func (s *Server) cabInit(mux *http.ServeMux) {
	s.cabScopeRoutes(mux)
	mux.HandleFunc("POST /api/v1/governance/meetings/{id}/compose", inTenant(s.composeMeeting))
	if s.eng == nil { // server senza motore (prove di base): niente modelli
		return
	}
	s.cab = changemodel.Register(s.eng, s.approvals, s.gov)
	if s.risk != nil {
		s.risk.UseChangeModels(s.cab)
	}
	if s.chg != nil {
		s.chg.ConnectModels()
	}
	mux.HandleFunc("GET /api/v1/change-models", inTenant(s.listChangeModels))
	mux.HandleFunc("POST /api/v1/change-models", inTenant(s.createChangeModel))
	mux.HandleFunc("POST /api/v1/change-models/preview", inTenant(s.previewChangeModel))
	mux.HandleFunc("GET /api/v1/change-models/{ref}", inTenant(s.getChangeModel))
	mux.HandleFunc("PATCH /api/v1/change-models/{ref}", inTenant(s.updateChangeModel))
	mux.HandleFunc("POST /api/v1/change-models/{ref}/revocation", inTenant(s.revokeChangeModel))
}

func (s *Server) listChangeModels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Non è di sola lettura: al primo uso prepara il tipo e mette in «Scaduto» i modelli la cui data è passata.
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.cab.List(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) createChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in changemodel.CreateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*changemodel.ModelView, error) {
		return s.cab.Create(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) getChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*changemodel.ModelView, error) {
		return s.cab.Get(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) updateChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in changemodel.DefinitionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*changemodel.ModelView, error) {
		return s.cab.Update(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) previewChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Condition string `json:"condition"`
		// Type: il tipo su cui valutare (predefinito i change).
		Type string `json:"type"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*changemodel.Preview, error) {
		return s.cab.PreviewCondition(r.Context(), tx, actorOf(r, p), in.Condition, in.Type)
	})
}

func (s *Server) revokeChangeModel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*changemodel.ModelView, error) {
		return s.cab.RevokeProposal(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Reason)
	})
}

// composeMeeting ricompone l'ordine del giorno della seduta (idempotente).
func (s *Server) composeMeeting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.ComposeAgenda(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}
