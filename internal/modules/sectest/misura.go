package sectest

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// DueCount riassume le scadenze dei test periodici per la misura degli indicatori «overdue_security_tests»
// (internal/api/report/indicators.go): Required sono le coppie applicazione e tipo di test con una ripetizione
// configurata, Overdue quelle con la prossima esecuzione già passata, Never quelle mai fatte.
type DueCount struct {
	Required int
	Overdue  int
	Never    int
}

// CountDue conta le scadenze di tutte le applicazioni attive, limitate ai tipi indicati (nessuno = tutti).
// Non guarda i permessi di chi chiama: gli indicatori misurano l'organizzazione intera.
func (s *Service) CountDue(ctx context.Context, tx pgx.Tx, kinds []string) (DueCount, error) {
	var c DueCount
	rows, err := s.dueRows(ctx, tx, "", "", 0)
	if err != nil {
		return c, err
	}
	for _, d := range rows {
		if len(kinds) > 0 && !slices.Contains(kinds, d.Kind) {
			continue
		}
		c.Required++
		switch d.Status {
		case DueOverdue:
			c.Overdue++
		case DueNever:
			c.Never++
		}
	}
	return c, nil
}
