package elements

import (
	"context"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
)

func (s *Server) blocksRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/types/{key}/locks", shared.InTenant(s.typeLocks))
	mux.HandleFunc("PUT /api/v1/types/{key}/locks/{field}", shared.InTenant(s.setTypeLock))
	mux.HandleFunc("PUT /api/v1/types/{key}/locks/{field}/correction", shared.InTenant(s.setLockCorrection))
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

// setLockCorrection sceglie i ruoli che correggono sul posto un dato bloccato (nessuno: si torna indietro di fase) e restituisce i blocchi aggiornati.
func (s *Server) setLockCorrection(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in lockCorrectionRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
		actor := shared.ActorOf(r, p)
		if err := s.Engine.SetCorrection(r.Context(), tx, actor, r.PathValue("key"), r.PathValue("field"), in.Roles); err != nil {
			return nil, err
		}
		return s.Engine.TypeLocksOf(r.Context(), tx, actor, r.PathValue("key"))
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

// lockAccess segna su ogni blocco se chi guarda può correggere il dato, oppure a chi chiederlo.
func (s *Server) lockAccess(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, locks map[string]engine.FieldLock) error {
	refs := make([]*engine.FieldLock, 0, len(locks))
	for k := range locks {
		l := locks[k]
		refs = append(refs, &l)
	}
	if err := s.Engine.LocksFor(ctx, tx, actor, el, refs...); err != nil {
		return err
	}
	for _, l := range refs {
		locks[l.Key] = *l
	}
	return nil
}

// elementLocks restituisce i campi bloccati di un elemento, con ciò che chi guarda può farne, e l'eventuale proposta di blocco.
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
		if err := s.lockAccess(r.Context(), tx, actor, el, o.Locks); err != nil {
			return nil, err
		}
		pr, err := s.Engine.LockProposalFor(r.Context(), tx, actor, el)
		if pr != nil {
			o.Proposal = pr
		}
		return o, err
	})
}
