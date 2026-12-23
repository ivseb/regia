package posture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/platform/sqlval"
)

// Card è un'applicazione come si presenta in ogni elenco: chi ne risponde, di che area è, di quali asset fa parte.
type Card struct {
	Application
	Assets []AssetRef `json:"assets"`
	// InHouse: la sviluppiamo noi, quindi ha rami e controlli nostri.
	InHouse bool `json:"in_house"`
}

// Catalog elenca le applicazioni in uso per chi legge DevSecOps, senza dire niente delle loro vulnerabilità.
func (s *Service) Catalog(ctx context.Context, tx pgx.Tx, actor engine.Actor, application string, mine bool) ([]Card, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	apps, err := s.fetch(ctx, tx, posturesql.ApplicationsParams{Application: application, OnlyMine: mine, MemberID: sqlval.OptionalString(actor.MemberID)}, actor)
	if err != nil {
		return nil, err
	}
	out, at := make([]Card, len(apps)), make(map[string]int, len(apps))
	for i, a := range apps {
		out[i], at[a.ID] = Card{Application: a, Assets: []AssetRef{}, InHouse: !a.thirdParty}, i
	}
	assets, err := posturesql.New(tx).ApplicationAssets(ctx, newScope(apps).ids)
	if err != nil {
		return nil, err
	}
	for _, r := range assets {
		c := &out[at[r.ApplicationID]]
		c.Assets = append(c.Assets, AssetRef{ID: r.ID, Key: r.Key, Title: r.Title})
	}
	return out, nil
}
