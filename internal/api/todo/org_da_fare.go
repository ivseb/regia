package todo

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Selettore dell'organizzazione: «nell'altra mi aspetta qualcosa?».
//
//	GET /api/v1/me/todo-elsewhere   per ogni altra organizzazione attiva di cui la persona è membro,
//	                                  quante cose ha in «Da fare» (lo stesso numero del campanello)
//
// Si leggono solo le organizzazioni di cui l'account è membro (p.Tenants): nulla delle altre. Chi ha
// il ruolo di fornitore non ha «Da fare» e non compare. Se il conteggio di un'organizzazione fallisce
// la voce manca: il selettore mostra il nome senza numero.
func (s *Server) orgDaFareRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/me/todo-elsewhere", shared.Session(s.todoElsewhere))
}

type todoElsewhere struct {
	TenantID string `json:"tenant_id"`
	Total    int    `json:"total"`
}

// todoElsewhere elenca, per ogni altra organizzazione attiva di cui la persona è membro, quante cose ha in «Da fare» (lo stesso numero del campanello).
// Se il conteggio di un'organizzazione fallisce la voce manca; le organizzazioni in cui è fornitore non compaiono.
func (s *Server) todoElsewhere(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out := []todoElsewhere{}
	for _, m := range p.Tenants {
		if m.TenantID == p.TenantID || !m.Active() || m.MemberType == "supplier" {
			continue
		}
		pp, err := s.Auth.ForTenant(r.Context(), p, m.TenantID)
		if err != nil {
			continue
		}
		var total int
		err = s.DB.InTenant(r.Context(), m.TenantID, db.TenantOpts{ReadOnly: true, Member: m.MemberID}, func(tx pgx.Tx) error {
			res, err := s.collectTodo(r, pp, tx, false)
			if err == nil {
				total = res.Counts.Total
			}
			return err
		})
		if err != nil {
			continue
		}
		out = append(out, todoElsewhere{TenantID: m.TenantID, Total: total})
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut[todoElsewhere]{Items: out})
}
