package devsecops

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	if !actor.Has(PermRead) || !(canSecure(actor) || CanConfigure(actor)) {
		return nil, nil
	}
	var u UnownedVulns
	if err := tx.QueryRow(ctx, `select count(*), count(*) filter (where f.severity = 'critical')
		from findings f where f.severity <> 'info' and f.assignee_id is null and f.stage in `+openStages+findingNotArchived).Scan(&u.Open, &u.Critical); err != nil {
		return nil, err
	}
	if u.Open == 0 {
		return nil, nil
	}
	return &u, nil
}
