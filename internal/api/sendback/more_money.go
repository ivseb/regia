package sendback

import (
	"context"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/asks"
	"regia/internal/modules/sendback"
)

// moreMoney manda alla firma i soldi che il business chiede in più, senza che il ritorno alla richiesta conosca le versioni del
// budget.
type moreMoney struct{ asks *asks.Service }

// AskMoney prepara la nuova versione del budget; falso se non ce n'è uno da rivedere.
func (m moreMoney) AskMoney(ctx context.Context, tx pgx.Tx, actor engine.Actor, in sendback.MoneyAsk) (bool, error) {
	if m.asks == nil {
		return false, nil
	}
	out, err := m.asks.Ask(ctx, tx, actor, asks.Input{Origin: asks.OriginBusiness, SourceID: in.ReturnID, ProjectID: in.ProjectID, RequestID: in.RequestID,
		DeltaCents: in.Cents, ExtraDays: in.Days, Reason: in.Reason})
	return err == nil && !out.None, err
}
