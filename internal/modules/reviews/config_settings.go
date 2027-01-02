package reviews

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Tempi e persone di una valutazione si possono cambiare anche dal pannello dell'elemento che la apre: arrivano
// con la versione del percorso e valgono dallo stesso momento (engine.VersionChanges).

func settingInput(r engine.ReviewSetting) TypeInput {
	return TypeInput{UnitID: r.UnitID, OwnerRoles: r.OwnerRoles, CompileDays: r.CompileDays, SLADays: r.SLADays,
		EscalationDays: r.EscalationDays, WatchDays: r.WatchDays, WatchRoles: r.WatchRoles, Mandatory: r.Mandatory}
}

// checkSettings controlla che la persona possa cambiare quei tipi e che i valori siano ammessi.
func (s *Service) checkSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, set []engine.ReviewSetting) error {
	for _, r := range set {
		t, err := s.reviewType(ctx, tx, r.Key)
		if err != nil {
			return err
		}
		if err := requireType(ctx, tx, actor, t.Key); err != nil {
			return err
		}
		if r.UnitID != nil {
			if err := requireTeamOrArea(ctx, tx, actor, r.UnitID, nil); err != nil {
				return err
			}
		}
		in := settingInput(r)
		if err := in.check(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

// applySettings scrive le modifiche; le valutazioni già aperte tengono il termine che hanno.
func (s *Service) applySettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, set []engine.ReviewSetting) error {
	for _, r := range set {
		if _, err := s.UpdateType(ctx, tx, actor, r.Key, settingInput(r)); err != nil {
			return err
		}
	}
	return nil
}
