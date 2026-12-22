package items

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/platform/i18n"
)

// Il passaggio viene annullato nella stessa transazione anche se parte dalla
// board, da una regola o dalla scheda. I bug ordinari restano indipendenti.
func RequireDefectVerification(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != core.TypeBug || ev.Element.StateCategory != "done" || ev.Overridden {
		return nil
	}
	pending, err := timesql.New(tx).PendingDefects(ctx, ev.Element.ID)
	if err != nil {
		return err
	}
	if pending && engine.ActsAsAdmin(ev.Actor) {
		if engine.ByAdminReasonOf(ctx) == "" && ev.Comment == "" {
			return engine.ErrByAdminReason("")
		}
		return nil
	}
	if pending {
		return engine.InvalidCode("validation.programs.verify", "stage", "%s", i18n.Tc(ctx, "programs.verify"))
	}
	return nil
}
