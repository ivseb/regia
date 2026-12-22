package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// planItemSupplier restituisce contratto, SAL e deliverable del fornitore di un work package.
func (s *Server) planItemSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.Supplier(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// updatePlanItemSupplier aggiorna i dati del fornitore di un work package (contratto, importo, valuta, contatto, se il fornitore dichiara i SAL). Serve poter pianificare il progetto.
func (s *Server) updatePlanItemSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.SupplierInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.UpdateSupplier(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// createClaim dichiara un SAL del work package del fornitore.
func (s *Server) createClaim(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ClaimInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.CreateClaim(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

type decisionInput struct {
	Outcome string `json:"outcome"` // accepted | rejected
	Note    string `json:"note"`
}

// decideClaim accetta o respinge (outcome accepted o rejected) il SAL dichiarato dal fornitore, con una nota. Lo decide il PM o il PMO del progetto.
func (s *Server) decideClaim(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in decisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.DecideClaim(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Outcome, in.Note)
	})
}

// createDeliverable aggiunge un deliverable a un work package del fornitore; il titolo è obbligatorio. Lo può fare chi pianifica il progetto o chi segue quella parte.
func (s *Server) createDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.DeliverableInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.CreateDeliverable(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// deliverDeliverable segna il deliverable come consegnato, con una nota. Lo può fare il contatto del fornitore, se il work package lo prevede, o il PM.
func (s *Server) deliverDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in noteInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.Deliver(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

// decideDeliverable accetta o respinge (outcome accepted o rejected) il deliverable consegnato, con una nota. Respinto, torna da consegnare.
func (s *Server) decideDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in decisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.DecideDeliverable(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Outcome, in.Note)
	})
}

// planItemContracts elenca i contratti collegabili al work package: quelli del suo fornitore o, senza fornitore, tutti quelli dei fornitori che chi chiama legge. Solo per chi pianifica.
func (s *Server) planItemContracts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.ContractOptions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return itemList(items), err
	})
}
