package status

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/calendar"
)

// fillEarnedValue completa i costi con CPI e SPI dell'ultima fotografia di earned value fino alla data; senza
// fotografia (o con l'earned value spento) i campi restano vuoti.
func fillEarnedValue(ctx context.Context, tx pgx.Tx, elementID string, asOf time.Time, cost *core.CostData) error {
	ev, err := reportsql.New(tx).LatestEarnedValue(ctx, reportsql.LatestEarnedValueParams{ElementID: elementID, AsOf: asOf})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if ev.Cpi != nil {
		v := math.Round(*ev.Cpi*100) / 100
		cost.CPI = &v
	}
	if ev.Spi != nil {
		v := math.Round(*ev.Spi*100) / 100
		cost.SPI = &v
	}
	if err == nil {
		cost.EVAsOf = core.DayPtr(&ev.PeriodEnd)
	}
	return nil
}

// lateReviews elenca le valutazioni della richiesta e dei suoi impatti scadute alla data, in giorni lavorativi.
func lateReviews(ctx context.Context, tx pgx.Tx, requestID string, asOf time.Time) ([]core.LateReview, error) {
	rows, err := reportsql.New(tx).LateReviews(ctx, reportsql.LateReviewsParams{RequestID: requestID, AsOf: &asOf})
	if err != nil {
		return nil, err
	}
	out := []core.LateReview{}
	for _, r := range rows {
		out = append(out, core.LateReview{Key: r.Ref, Title: r.Title, Team: r.Team, Due: core.Day(*r.DueOn),
			LateDays: calendar.Late(*r.DueOn, asOf), Mandatory: r.Mandatory})
	}
	return out, nil
}

// blockedImpacts elenca gli impatti fermi per una dipendenza, una valutazione obbligatoria scaduta o un esito negativo.
func blockedImpacts(ctx context.Context, tx pgx.Tx, requestID string, asOf time.Time) ([]core.BlockedImpact, error) {
	rows, err := reportsql.New(tx).BlockedImpacts(ctx, reportsql.BlockedImpactsParams{RequestID: requestID, AsOf: &asOf})
	if err != nil {
		return nil, err
	}
	out := []core.BlockedImpact{}
	for _, r := range rows {
		out = append(out, core.BlockedImpact(r))
	}
	return out, nil
}
