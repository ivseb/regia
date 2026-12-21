package elements

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
)

func (s *Server) blocksRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/types/{key}/locks", shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
			return s.Engine.TypeLocksOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
		})
	}))
	mux.HandleFunc("PUT /api/v1/types/{key}/locks/{field}", shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in struct {
			Until string `json:"until"`
		}
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
			return s.Engine.SetTypeLock(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), r.PathValue("field"), in.Until)
		})
	}))
	mux.HandleFunc("POST /api/v1/types/{key}/locks/proposal", shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in struct {
			Accept bool `json:"accept"`
		}
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
			return s.Engine.DecideLockProposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Accept)
		})
	}))
	mux.HandleFunc("GET /api/v1/elements/{ref}/locks", shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		type out struct {
			Locks    map[string]engine.FieldLock `json:"locks"`
			Proposal []engine.TypeLockItem       `json:"proposal"`
		}
		shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*out, error) {
			actor := shared.ActorOf(r, p)
			el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
			if err != nil {
				return nil, err
			}
			o := &out{Proposal: []engine.TypeLockItem{}}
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
	}))
}
