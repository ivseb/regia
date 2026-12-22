package elements

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
)

func (s *Server) blocksRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/types/{key}/locks", shared.InTenant(s.typeLocks))
	mux.HandleFunc("PUT /api/v1/types/{key}/locks/{field}", shared.InTenant(s.setTypeLock))
	mux.HandleFunc("POST /api/v1/types/{key}/locks/proposal", shared.InTenant(s.decideLockProposal))
	mux.HandleFunc("GET /api/v1/elements/{ref}/locks", shared.InTenant(s.elementLocks))
}

// typeLocks restituisce i blocchi dei campi di un tipo di elemento.
func (s *Server) typeLocks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
		return s.Engine.TypeLocksOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// setTypeLock blocca un campo di un tipo di elemento fino alla data indicata e restituisce i blocchi aggiornati.
func (s *Server) setTypeLock(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in setLockRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
		return s.Engine.SetTypeLock(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), r.PathValue("field"), in.Until)
	})
}

// decideLockProposal accetta o rifiuta la proposta di blocco di un tipo di elemento e restituisce i blocchi aggiornati.
func (s *Server) decideLockProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in lockProposalRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
		return s.Engine.DecideLockProposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Accept)
	})
}

// elementLocks restituisce i campi bloccati di un elemento e l'eventuale proposta di blocco; chi amministra l'organizzazione li vede come modificabili d'ufficio.
func (s *Server) elementLocks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*elementLocksResponse, error) {
		actor := shared.ActorOf(r, p)
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		o := &elementLocksResponse{Proposal: []engine.TypeLockItem{}}
		if o.Locks, err = s.Engine.ElementLocks(r.Context(), tx, el); err != nil {
			return nil, err
		}
		if engine.ActsAsAdmin(actor) { // chi amministra li modifica d'ufficio (engine.LockedByAdmin)
			for k, l := range o.Locks {
				l.ByAdmin = true
				o.Locks[k] = l
			}
		}
		pr, err := s.Engine.LockProposalFor(r.Context(), tx, actor, el)
		if pr != nil {
			o.Proposal = pr
		}
		return o, err
	})
}
