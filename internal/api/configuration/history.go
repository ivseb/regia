package configuration

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	audithttp "regia/internal/api/audit"
	"regia/internal/api/shared"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// auditPage restituisce una pagina del registro di audit dell'organizzazione, dalla più recente, con i nomi di chi ha agito e degli oggetti citati.
// Si filtra per azione, entità, membro e intervallo di date; `limit` va da 1 a 500 (di default 50) e `before` riparte dall'ultimo `next_before`. Serve `audit.read`.
func (s *Server) auditPage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var before *int64
	if v := r.URL.Query().Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "before deve essere un numero")
			return
		}
		before = &n
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "limit tra 1 e 500")
			return
		}
		limit = n
	}
	// Filtri del Registro di audit (admin.go): azione (anche per prefisso, es. "member"),
	// tipo ed id dell'entità, membro che ha agito, intervallo di date.
	f, ok := audithttp.AuditFilters(w, r)
	if !ok {
		return
	}
	var items []audithttp.AuditEntry
	var more bool
	var actors map[string]string
	var restorable []int64
	var entities map[string]audithttp.AuditEntity
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		// Uno in più di quelli chiesti: dice se ci sono eventi precedenti, senza offrire una pagina vuota.
		items, err = audit.Search(r.Context(), tx, before, limit+1, f.Filter())
		if err != nil {
			return err
		}
		if more = len(items) > limit; more {
			items = items[:limit]
		}
		if actors, err = audithttp.AuditActors(r.Context(), tx, items); err != nil {
			return err
		}
		if entities, err = audithttp.AuditEntities(r.Context(), tx, items); err != nil {
			return err
		}
		restorable = s.restorableSeqs(r.Context(), tx, shared.ActorOf(r, p), items)
		return nil
	})
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	if items == nil {
		items = []audithttp.AuditEntry{}
	}
	// restorable: gli eventi che chi legge può ripristinare («Ripristina questi valori»).
	// entities: chiave e nome degli oggetti citati (audit.go), per non mostrare identificativi.
	resp := auditPageOut{Items: items, Actors: actors, Restorable: restorable, Entities: entities}
	if more {
		resp.NextBefore = &items[len(items)-1].Seq
	}
	shared.WriteJSON(w, http.StatusOK, resp)
}
