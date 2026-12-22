package providers

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
)

// AppProviders: i fornitori ICT da cui dipende un'applicazione, per il blocco «Fornitori» della sua
// scheda. Si collegano e si scollegano da lì con gli stessi comandi della
// scheda del fornitore (risk.admin).
type AppProviders struct {
	Providers []core.Ref `json:"providers"`
	CanEdit   bool       `json:"can_edit"`
}

// ApplicationProviders elenca i fornitori ICT di un'applicazione (element.read).
func (s *Service) ApplicationProviders(ctx context.Context, tx pgx.Tx, actor engine.Actor, appRef string) (*AppProviders, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	app, err := s.ResolveTyped(ctx, tx, actor, appRef, core.AppType)
	if err != nil {
		return nil, err
	}
	refs, err := core.TargetsOf(ctx, tx, core.RelProvidedBy, app.ID, true)
	if err != nil {
		return nil, err
	}
	if refs == nil {
		refs = []core.Ref{}
	}
	return &AppProviders{Providers: refs, CanEdit: actor.Has(core.PermAdmin)}, nil
}
