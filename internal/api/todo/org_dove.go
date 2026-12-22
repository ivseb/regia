package todo

import (
	"net/http"
	"regexp"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// «Questo è in un'altra organizzazione»: chi apre l'indirizzo di un
// elemento che sta in un'altra delle sue organizzazioni vede «Questo è nell'organizzazione X: vai»,
// invece di «non trovato».
//
//	GET /api/v1/me/where?key=REQ-12   le altre organizzazioni attive di cui la persona è membro in cui
//	                                  esiste (e può vedere) l'elemento con quella chiave
//
// Non rivela nulla delle organizzazioni di cui la persona non è membro: si guardano solo quelle di
// p.Tenants, con la persona come membro (riservatezza compresa).
func (s *Server) orgDoveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/me/where", shared.Session(s.whereExists))
}

var elementKeyRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,30}-\d{1,9}$`)

type doveOrg struct {
	TenantID string `json:"tenant_id"`
	Name     string `json:"name"`
}

// whereExists elenca le altre organizzazioni attive di cui la persona è membro in cui esiste, e può vedere, l'elemento con la chiave indicata (parametro key).
// Se la chiave non ha la forma di una chiave di elemento risponde con un elenco vuoto; delle organizzazioni di cui la persona non è membro non rivela nulla.
func (s *Server) whereExists(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	out := []doveOrg{}
	if !elementKeyRe.MatchString(key) {
		shared.WriteJSON(w, http.StatusOK, itemsOut[doveOrg]{Items: out})
		return
	}
	for _, m := range p.Tenants {
		if m.TenantID == p.TenantID || !m.Active() || m.MemberType == "supplier" {
			continue
		}
		var found bool
		err := s.DB.InTenant(r.Context(), m.TenantID, db.TenantOpts{ReadOnly: true, Member: m.MemberID}, func(tx pgx.Tx) error {
			var err error
			found, err = engine.ElementRefVisible(r.Context(), tx, key)
			return err
		})
		if err == nil && found {
			out = append(out, doveOrg{TenantID: m.TenantID, Name: m.Name})
		}
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut[doveOrg]{Items: out})
}
