package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// Blocchi per fase dei campi (internal/engine/fields_blocchi.go): la configurazione per tipo (pagina dei
// campi e scheda del processo), la proposta dei blocchi consigliati e i blocchi in vigore su un elemento.
//
//	GET  /api/v1/types/{key}/locks            «modificabile fino a» di campi e dati del tipo
//	PUT  /api/v1/types/{key}/locks/{field}    {until}: cambia il blocco ("" = sempre modificabile)
//	POST /api/v1/types/{key}/locks/proposal   {accept}: accetta o scarta i blocchi consigliati
//	GET  /api/v1/elements/{ref}/locks         blocchi in vigore e proposta da decidere (per chi può)

func (s *Server) blocchiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/types/{key}/locks", inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
			return s.eng.TypeLocksOf(r.Context(), tx, actorOf(r, p), r.PathValue("key"))
		})
	}))
	mux.HandleFunc("PUT /api/v1/types/{key}/locks/{field}", inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in struct {
			Until string `json:"until"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
			return s.eng.SetTypeLock(r.Context(), tx, actorOf(r, p), r.PathValue("key"), r.PathValue("field"), in.Until)
		})
	}))
	mux.HandleFunc("POST /api/v1/types/{key}/locks/proposal", inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in struct {
			Accept bool `json:"accept"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.TypeLocks, error) {
			return s.eng.DecideLockProposal(r.Context(), tx, actorOf(r, p), r.PathValue("key"), in.Accept)
		})
	}))
	mux.HandleFunc("GET /api/v1/elements/{ref}/locks", inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		type out struct {
			Locks    map[string]engine.FieldLock `json:"locks"`
			Proposal []engine.TypeLockItem       `json:"proposal"`
		}
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*out, error) {
			actor := actorOf(r, p)
			el, err := s.eng.Get(r.Context(), tx, actor, r.PathValue("ref"))
			if err != nil {
				return nil, err
			}
			o := &out{Proposal: []engine.TypeLockItem{}}
			if o.Locks, err = s.eng.ElementLocks(r.Context(), tx, el); err != nil {
				return nil, err
			}
			if engine.ActsAsAdmin(actor) { // chi amministra li modifica d'ufficio (engine.LockedByAdmin)
				for k, l := range o.Locks {
					l.ByAdmin = true
					o.Locks[k] = l
				}
			}
			pr, err := s.eng.LockProposalFor(r.Context(), tx, actor, el)
			if pr != nil {
				o.Proposal = pr
			}
			return o, err
		})
	}))
}
