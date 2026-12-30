package demand

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand/internal/requestsql"
)

// ProposedSponsor è lo sponsor che l'organigramma suggerisce a chi apre una richiesta, con l'unità di cui risponde.
type ProposedSponsor struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	Unit     string `json:"unit"`
}

// ProposeSponsor propone il primo responsabile che si incontra salendo dall'unità che chiede. Salta chi apre la richiesta,
// a meno che l'organizzazione gli permetta di esserne lo sponsor. Nil se non c'è nessuno: è un suggerimento, mai un obbligo.
func ProposeSponsor(ctx context.Context, tx pgx.Tx, actor engine.Actor, unitID string) (*ProposedSponsor, error) {
	if ok, err := CanOpenRequests(ctx, tx, actor); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	allowed, err := approval.OpenerMaySign(ctx, tx)
	if err != nil {
		return nil, err
	}
	if allowed {
		return ManagerAbove(ctx, tx, unitID, "")
	}
	return ManagerAbove(ctx, tx, unitID, actor.MemberID)
}

// ManagerAbove è il responsabile attivo più vicino salendo da un'unità, saltando la persona skip (vuota: nessuna); nil se
// non ce n'è.
func ManagerAbove(ctx context.Context, tx pgx.Tx, unitID, skip string) (*ProposedSponsor, error) {
	if !engine.IsUUID(unitID) {
		return nil, nil
	}
	row, err := requestsql.New(tx).ManagerAbove(ctx, requestsql.ManagerAboveParams{UnitID: unitID, ExceptID: skip})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ProposedSponsor{MemberID: row.MemberID, Name: row.Name, Unit: row.Unit}, nil
}
