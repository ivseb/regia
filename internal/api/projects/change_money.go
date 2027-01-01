package projects

import (
	"context"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/asks"
	"regia/internal/modules/projects"
)

// changeMoney dà alle variazioni dei progetti il modo di chiedere altri soldi, senza che i progetti conoscano la finanza.
type changeMoney struct{ asks *asks.Service }

// InForce: quanto ha il progetto in tutto, anni dopo compresi.
func (m changeMoney) InForce(ctx context.Context, tx pgx.Tx, projectID string) (int64, bool, error) {
	return m.asks.InForce(ctx, tx, projectID)
}

// Ask manda alla firma la nuova versione del budget.
func (m changeMoney) Ask(ctx context.Context, tx pgx.Tx, actor engine.Actor, in projects.MoneyAsk) (*projects.MoneyBlock, error) {
	out, err := m.asks.Ask(ctx, tx, actor, asks.Input{Origin: asks.OriginChange, SourceID: in.ChangeID, ProjectID: in.ProjectID, DeltaCents: in.DeltaCents, Reason: in.Reason})
	if err != nil || out.Blocked == nil {
		return nil, err
	}
	return &projects.MoneyBlock{Code: out.Blocked.Code, Params: out.Blocked.Params, Err: out.Blocked.Err}, nil
}

// Withdraw ritira i soldi chiesti dalla variazione.
func (m changeMoney) Withdraw(ctx context.Context, tx pgx.Tx, actor engine.Actor, changeID, reason string) (bool, error) {
	return m.asks.Withdraw(ctx, tx, actor, changeID, reason)
}

// changeAsks riporta alla variazione che cosa succede ai soldi che ha chiesto.
type changeAsks struct{ projects *projects.Service }

// Sent: la variazione aspetta la firma insieme al budget.
func (c changeAsks) Sent(ctx context.Context, tx pgx.Tx, _ engine.Actor, sourceID, requestID string) error {
	return c.projects.MoneySent(ctx, tx, sourceID, requestID)
}

// Back: la variazione torna da inviare, con il motivo.
func (c changeAsks) Back(ctx context.Context, tx pgx.Tx, actor engine.Actor, sourceID string, why asks.Blocked) error {
	return c.projects.MoneyBack(ctx, tx, actor, sourceID, projects.MoneyBlock{Code: why.Code, Params: why.Params})
}

// Closed: chi ha firmato i soldi ha deciso anche la variazione.
func (c changeAsks) Closed(ctx context.Context, tx pgx.Tx, actor engine.Actor, sourceID, status, note string) error {
	return c.projects.MoneyDecided(ctx, tx, actor, sourceID, status, note)
}
