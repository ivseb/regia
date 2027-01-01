package asks

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/asks/internal/asksql"
	"regia/internal/platform/sqlval"
)

// follower è ciò che la finanza dice delle versioni nate da una domanda, da qualunque pagina le si tocchi.
type follower struct{ *Service }

var _ finance.AskFollower = follower{}

// Follows dice se la versione nasce da una domanda ancora aperta.
func (f follower) Follows(ctx context.Context, tx pgx.Tx, budgetID string) (bool, error) {
	_, err := asksql.New(tx).OpenAskOfBudget(ctx, budgetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// Submitting collega alla domanda ferma la versione scritta a mano che la copre, e mette a nome di chi la invia quella preparata
// per conto di un altro.
func (f follower) Submitting(ctx context.Context, tx pgx.Tx, a engine.Actor, b *finance.Budget) error {
	q := asksql.New(tx)
	row, err := q.OpenAskOfBudget(ctx, b.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return f.fill(ctx, tx, b)
	}
	if err != nil || sqlval.Deref(row.AskedBy) == a.MemberID {
		return err
	}
	return q.PreparedBy(ctx, asksql.PreparedByParams{ID: b.ID, MemberID: sqlval.OptionalString(a.MemberID)})
}

func (f follower) fill(ctx context.Context, tx pgx.Tx, b *finance.Budget) error {
	if b.Kind != "revised" || b.BasedOnID == nil {
		return nil
	}
	q := asksql.New(tx)
	before, err := q.BudgetTotal(ctx, *b.BasedOnID)
	if err != nil {
		return err
	}
	row, err := q.AskToFill(ctx, asksql.AskToFillParams{ElementID: b.ElementID, AddedCents: b.TotalCents + b.LaterCents - before.Cents})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return q.SetAskBudget(ctx, asksql.SetAskBudgetParams{ID: row.ID, BudgetID: &b.ID, ElementID: b.ElementID, BaseCents: &before.Cents})
}

// Submitted segna la domanda come in attesa di firma e lo dice a chi l'ha fatta.
func (f follower) Submitted(ctx context.Context, tx pgx.Tx, a engine.Actor, budgetID, requestID string) error {
	q := asksql.New(tx)
	row, err := q.OpenAskOfBudget(ctx, budgetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := q.SubmitAsk(ctx, row.ID); err != nil {
		return err
	}
	if src := f.sources[row.Origin]; src != nil {
		return src.Sent(ctx, tx, a, row.SourceID, requestID)
	}
	return nil
}

// Decided applica la decisione sulla versione alla domanda. Rinviata o ritirata, la domanda non si perde: torna da inviare.
func (f follower) Decided(ctx context.Context, tx pgx.Tx, a engine.Actor, budgetID, outcome, comment string) (bool, error) {
	q := asksql.New(tx)
	row, err := q.OpenAskOfBudget(ctx, budgetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch outcome {
	case "approved", "approved_with_conditions":
		now, err := q.BudgetTotal(ctx, budgetID)
		if err != nil {
			return false, err
		}
		granted := row.DeltaCents
		if row.BaseCents != nil {
			granted = now.Cents - *row.BaseCents
		}
		if granted != row.DeltaCents {
			// Chi aspetta i soldi legge perché sono meno di quelli chiesti, accanto al commento di chi ha firmato.
			comment = strings.TrimSpace(strings.TrimSpace(comment) + " " + now.ReductionReason)
		}
		return true, f.finish(ctx, tx, a, row, StatusApproved, &granted, comment, sqlval.Deref(now.CreatedBy))
	case "rejected":
		return true, f.finish(ctx, tx, a, row, StatusRejected, nil, comment)
	}
	closed, err := q.WorkClosed(ctx, asksql.WorkClosedParams{ElementID: row.ElementID, ProjectID: row.ProjectID})
	if err != nil {
		return false, err
	}
	if closed {
		return true, f.finish(ctx, tx, a, row, StatusWithdrawn, nil, comment)
	}
	why := Blocked{Code: "validation.finance.ask_withdrawn", Params: map[string]string{"note": comment, "detail": "il budget è stato ritirato dalla firma: " + comment}}
	if outcome == "deferred" {
		why = Blocked{Code: "validation.finance.ask_deferred", Params: map[string]string{"note": comment, "detail": "chi decide ha rinviato: " + comment}}
	}
	return false, f.block(ctx, tx, a, row, why)
}
