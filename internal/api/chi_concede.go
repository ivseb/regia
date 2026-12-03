package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
)

// Chi concede ruoli e deleghe (seconda verifica per compiti, ondata B): dove manca un permesso
// l'interfaccia dice «chiedilo a …» con un nome invece di un errore. Ruoli e deleghe della
// configurazione li assegna chi amministra l'organizzazione: qui i loro nomi, al massimo tre,
// escluso chi chiede. Lo legge chiunque sia nell'organizzazione, come i responsabili delle aree.
//
//	GET /api/v1/grantors   {"names": ["Mario Rossi", ...]}
func (s *Server) grantorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/grantors", inTenant(s.grantors))
}

func (s *Server) grantors(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	me := actorOf(r, p).MemberID
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		rows, err := tx.Query(r.Context(), `
			select m.display_name from members m
			where m.status = 'active' and m.member_type = 'standard' and m.id is distinct from nullif($1, '')::uuid and exists (
			  select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
			  where ra.space_id is null and ro.permissions && array['*', 'tenant.admin']
			    and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))))
			order by m.display_name limit 3`, me)
		if err != nil {
			return nil, err
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if names == nil {
			names = []string{}
		}
		return map[string]any{"names": names}, err
	})
}
