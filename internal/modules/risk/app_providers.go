package risk

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// AppProviders: i fornitori ICT da cui dipende un'applicazione, per il blocco «Fornitori» della sua
// scheda (verifica di usabilità, F19). Si collegano e si scollegano da lì con gli stessi comandi della
// scheda del fornitore (risk.admin).
type AppProviders struct {
	Providers []Ref `json:"providers"`
	CanEdit   bool  `json:"can_edit"`
}

// ApplicationProviders elenca i fornitori ICT di un'applicazione (element.read).
func (s *Service) ApplicationProviders(ctx context.Context, tx pgx.Tx, actor engine.Actor, appRef string) (*AppProviders, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	app, err := s.resolveTyped(ctx, tx, actor, appRef, AppType)
	if err != nil {
		return nil, err
	}
	refs, err := targetsOf(ctx, tx, RelProvidedBy, app.ID, true)
	if err != nil {
		return nil, err
	}
	if refs == nil {
		refs = []Ref{}
	}
	return &AppProviders{Providers: refs, CanEdit: actor.Has(PermAdmin)}, nil
}
