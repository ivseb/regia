package finance

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/finance/internal/structuresql"
)

// Category è una categoria di costo; Nature è capex o opex e Sourcing dice se il costo è interno o esterno.
type Category struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Code     *string `json:"code"`
	ParentID *string `json:"parent_id"`
	Nature   string  `json:"nature"`   // capex | opex
	Sourcing string  `json:"sourcing"` // internal | external
	Active   bool    `json:"active"`
}

// Categories elenca le categorie di costo, anche quelle disattivate; elenco vuoto, mai nil, in caso di errore.
func (s *Service) Categories(ctx context.Context, tx pgx.Tx) ([]Category, error) {
	rows, err := structuresql.New(tx).Categories(ctx)
	if err != nil {
		return []Category{}, err
	}
	out := make([]Category, 0, len(rows))
	for _, r := range rows {
		out = append(out, Category(r))
	}
	return out, nil
}
