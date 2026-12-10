package api

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// «Questo è in un'altra organizzazione» (verifica di usabilità C30): chi apre l'indirizzo di un
// elemento che sta in un'altra delle sue organizzazioni vede «Questo è nell'organizzazione X: vai»,
// invece di «non trovato».
//
//	GET /api/v1/me/dove?key=REQ-12   le altre organizzazioni attive di cui la persona è membro in cui
//	                                  esiste (e può vedere) l'elemento con quella chiave
//
// Non rivela nulla delle organizzazioni di cui la persona non è membro: si guardano solo quelle di
// p.Tenants, con la persona come membro (riservatezza compresa).
func (s *Server) orgDoveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/me/dove", session(s.doveEsiste))
}

var chiaveElementoRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,30}-\d{1,9}$`)

type doveOrg struct {
	TenantID string `json:"tenant_id"`
	Name     string `json:"name"`
}

func (s *Server) doveEsiste(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	out := []doveOrg{}
	if !chiaveElementoRe.MatchString(key) {
		writeJSON(w, http.StatusOK, map[string]any{"items": out})
		return
	}
	for _, m := range p.Tenants {
		if m.TenantID == p.TenantID || !m.Active() || m.MemberType == "supplier" {
			continue
		}
		var found bool
		err := s.db.InTenant(r.Context(), m.TenantID, db.TenantOpts{ReadOnly: true, Member: m.MemberID}, func(tx pgx.Tx) error {
			return tx.QueryRow(r.Context(), `select exists (select 1 from elements e
				where e.ref in ($1, upper($1)) and e.deleted_at is null and not e.is_draft
				  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))`, key).Scan(&found)
		})
		if err == nil && found {
			out = append(out, doveOrg{TenantID: m.TenantID, Name: m.Name})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}
