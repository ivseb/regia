package remedy

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/vulns"
)

// UnownedVulns conta le vulnerabilità da correggere che nessuno ha in carico. Servono a «Da fare»:
// chi decide da sicurezza non deve leggere «Hai finito» mentre l'arretrato è senza assegnatario.
type UnownedVulns struct {
	Open     int `json:"open"`
	Critical int `json:"critical"`
}

// Unowned restituisce il conto per chi decide da sicurezza o configura DevSecOps; nil per gli
// altri, a cui l'arretrato di tutti non va messo davanti.
func (s *Service) Unowned(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*UnownedVulns, error) {
	if !actor.Has(core.PermRead) || !(vulns.CanSecure(actor) || core.CanConfigure(actor)) {
		return nil, nil
	}
	// Si conta come nella pagina Vulnerabilità (InterventionList.countUnowned): stessa regola, stesso numero.
	l, err := s.InterventionsOf(ctx, tx, actor, InterventionFilter{summaryOnly: true})
	if err != nil {
		return nil, err
	}
	if l.Unowned.Open == 0 {
		return nil, nil
	}
	return &l.Unowned, nil
}
