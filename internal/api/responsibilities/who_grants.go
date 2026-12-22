package responsibilities

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
)

// Chi concede ruoli e deleghe: dove manca un permesso
// l'interfaccia dice «chiedilo a …» con un nome invece di un errore. Ruoli e deleghe della
// configurazione li assegna chi amministra l'organizzazione: qui i loro nomi, al massimo tre,
// escluso chi chiede. Lo legge chiunque sia nell'organizzazione, come i responsabili delle aree.
//
//	GET /api/v1/grantors   {"names": ["Mario Rossi", ...]}
func (s *Server) grantorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/grantors", shared.InTenant(s.grantors))
}

// grantors elenca i nomi, al massimo tre e senza chi chiede, di chi può concedere ruoli e deleghe, per dire a chi manca un permesso «chiedilo a …».
// Lo legge chiunque sia nell'organizzazione.
func (s *Server) grantors(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	me := shared.ActorOf(r, p).MemberID
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (grantorsOut, error) {
		names, err := admin.GrantorNames(r.Context(), tx, me)
		return grantorsOut{Names: names}, err
	})
}

type grantorsOut struct {
	Names []string `json:"names"`
}
