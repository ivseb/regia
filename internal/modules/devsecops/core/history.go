package core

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

// Window dà il frammento « limit N offset M » da accodare alla query; senza pagina (nil) dà
// il frammento di riserva indicato. Limite fuori da 1–100 torna a 25.
func (p *HistoryPage) Window(fallback string) string {
	if p == nil {
		return fallback
	}
	p.normalize()
	return " limit " + strconv.Itoa(p.Limit) + " offset " + strconv.Itoa(p.Offset)
}

func (p *HistoryPage) normalize() {
	if p.Limit < 1 || p.Limit > 100 {
		p.Limit = 25
	}
	p.Offset = max(p.Offset, 0)
}

// LimitOffset dà la finestra della pagina come parametri di query tipizzata; senza pagina
// vale il tetto indicato, come il frammento di window.
func (p *HistoryPage) LimitOffset(fallback int64) (int64, int64) {
	if p == nil {
		return fallback, 0
	}
	p.normalize()
	return int64(p.Limit), int64(p.Offset)
}

// Count resta testuale: il frammento «from» con i filtri lo compone chi chiama.
func (p *HistoryPage) Count(ctx context.Context, tx pgx.Tx, from string, args ...any) error {
	if p == nil {
		return nil
	}
	return tx.QueryRow(ctx, "select count(*) "+from, args...).Scan(&p.Total)
}
