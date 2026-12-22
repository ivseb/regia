package admin

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
)

// SimulableRow è una persona che si può simulare, con i dati strutturati ancora in JSON.
type SimulableRow struct {
	MemberID, DisplayName, Email, MemberType         string
	LastLoginAt                                      *time.Time
	Roles, ObjectRoles, Groups, Teams, Bodies, Units []byte
	Supplier                                         string
}

// SimulablePeople elenca le persone che si possono simulare, escluso il membro reale indicato: attive, con un
// accesso, e per ognuna da dove le arrivano i permessi (ruoli, ruoli sugli oggetti, gruppi, team, organi, unità)
// e il fornitore.
func SimulablePeople(ctx context.Context, tx pgx.Tx, realMember string) ([]SimulableRow, error) {
	rows, err := membersql.New(tx).SimulablePeople(ctx, realMember)
	if err != nil {
		return nil, err
	}
	var out []SimulableRow
	for _, r := range rows {
		out = append(out, SimulableRow(r))
	}
	return out, nil
}
