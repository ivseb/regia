package governance

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
	"regia/internal/platform/auth"
)

// BodyToRatify: le decisioni prese dall'organo fuori seduta e non ancora ratificate (sola lettura).
func (s *Server) BodyToRatify(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[governance.RatifyItem], error) {
		if cabPath(r) {
			if err := requireCAB(r.Context(), tx, r.PathValue("id"), true); err != nil {
				return itemsOut[governance.RatifyItem]{}, err
			}
		}
		a := shared.ActorOf(r, p)
		if _, err := s.GovernanceService.Bodies(r.Context(), tx, a, true); err != nil {
			return itemsOut[governance.RatifyItem]{}, err
		}
		all, err := governance.OffSessionToRatify(r.Context(), tx, r.PathValue("id"))
		if err != nil {
			return itemsOut[governance.RatifyItem]{}, err
		}
		// Qui si guarda soltanto: un elemento che chi legge non può aprire non si nomina. Nell'ordine del giorno della
		// seduta entra comunque, perché va ratificato (governance/agenda.go).
		items := []governance.RatifyItem{}
		for _, it := range all {
			if cabPath(r) {
				cabItem, err := devsecops.IsChangeSubject(r.Context(), tx, it.ElementID)
				if err != nil {
					return itemsOut[governance.RatifyItem]{}, err
				}
				if !cabItem {
					continue
				}
			}
			ok, err := s.Engine.CanRead(r.Context(), tx, a, it.ElementID)
			if err != nil {
				return itemsOut[governance.RatifyItem]{}, err
			}
			if ok {
				items = append(items, it)
			}
		}
		return itemsOut[governance.RatifyItem]{items}, nil
	})
}
