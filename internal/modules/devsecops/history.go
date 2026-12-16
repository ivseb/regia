package devsecops

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// HistoryPage è opzionale per i lettori che usano ancora la risposta
// originale. Il conteggio riutilizza gli stessi vincoli della pagina.
type HistoryPage struct {
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
	Total  int    `json:"total"`
	Search string `json:"-"`
}

func (p *HistoryPage) window(fallback string) string {
	if p == nil {
		return fallback
	}
	if p.Limit < 1 || p.Limit > 100 {
		p.Limit = 25
	}
	p.Offset = max(p.Offset, 0)
	return " limit " + strconv.Itoa(p.Limit) + " offset " + strconv.Itoa(p.Offset)
}

func (p *HistoryPage) count(ctx context.Context, tx pgx.Tx, from string, args ...any) error {
	if p == nil {
		return nil
	}
	return tx.QueryRow(ctx, "select count(*) "+from, args...).Scan(&p.Total)
}
