package approval

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval/internal/approvalsql"
)

// StepDecision è la decisione già presa sul passo da firmare.
type StepDecision struct {
	Outcome string    `json:"outcome"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
	Note    string    `json:"note"`
	// Mine: la decisione l'ha presa chi guarda («Hai firmato il …»).
	Mine bool `json:"mine"`
}

// StepAskedBy dice chi ha chiesto la firma e quando, per chi deve firmare e vuole prima fare una domanda.
type StepAskedBy struct {
	By    string    `json:"by"`
	Email string    `json:"email,omitempty"`
	At    time.Time `json:"at"`
}

// StepAsked legge chi ha chiesto la firma; nil se l'ha chiesta la persona stessa o la richiesta non esiste.
func StepAsked(ctx context.Context, tx pgx.Tx, requestID, memberID string) (*StepAskedBy, error) {
	row, err := approvalsql.New(tx).StepAsked(ctx, approvalsql.StepAskedParams{RequestID: requestID, MemberID: memberID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &StepAskedBy{By: row.DisplayName, Email: row.Email, At: row.RequestedAt}, err
}

// StepDecided legge la decisione presa sul passo; nil se il passo aspetta ancora.
func StepDecided(ctx context.Context, tx pgx.Tx, stepID, memberID string) (*StepDecision, error) {
	row, err := approvalsql.New(tx).StepDecided(ctx, approvalsql.StepDecidedParams{StepID: stepID, MemberID: memberID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := &StepDecision{Outcome: row.Decision, By: row.DecidedByName, Note: row.Note, Mine: row.Mine}
	if row.DecidedAt != nil {
		d.At = *row.DecidedAt
	}
	return d, nil
}
