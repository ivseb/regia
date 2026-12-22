package demand

import (
	"cmp"
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/demand/internal/requestsql"
)

// Column raccoglie i dati della domanda che la lista delle richieste mostra come colonne
// (unità, sponsor, stima, scadenza normativa, punteggio, giorni nella fase corrente).
type Column struct {
	Unit               *string    `json:"unit"`
	Sponsor            *string    `json:"sponsor"`
	EstimateLowCents   *int64     `json:"estimate_low_cents"`
	EstimateHighCents  *int64     `json:"estimate_high_cents"`
	RegulatoryDeadline *time.Time `json:"regulatory_deadline"`
	IsMandatory        bool       `json:"is_mandatory"`
	Score              *float64   `json:"score"`
	DaysInState        int        `json:"days_in_state"`
}

// Columns restituisce le colonne della domanda per gli elementi indicati (per id). Gli
// elementi che non sono richieste non compaiono. Vale la visibilità della sessione (RLS).
func (s *Service) Columns(ctx context.Context, tx pgx.Tx, ids []string) (map[string]Column, error) {
	out := map[string]Column{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := requestsql.New(tx).ListColumns(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ElementID] = Column{
			Unit: row.Unit, Sponsor: cmp.Or(row.SponsorMember, row.SponsorGroup),
			EstimateLowCents: row.EstimateLowCents, EstimateHighCents: row.EstimateHighCents,
			RegulatoryDeadline: row.RegulatoryDeadline, IsMandatory: row.IsMandatory,
			Score: row.Score, DaysInState: int(row.DaysInState),
		}
	}
	return out, nil
}
