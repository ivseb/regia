package approval

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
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
	var a StepAskedBy
	err := tx.QueryRow(ctx, `select m.display_name, coalesce(m.email, ''), rq.requested_at from approval_requests rq
		join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
		where rq.id::text = $1 and m.id::text <> $2`, requestID, memberID).Scan(&a.By, &a.Email, &a.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &a, err
}

// StepDecided legge la decisione presa sul passo; nil se il passo aspetta ancora.
func StepDecided(ctx context.Context, tx pgx.Tx, stepID, memberID string) (*StepDecision, error) {
	var d StepDecision
	var at *time.Time
	err := tx.QueryRow(ctx, `select st.decision, coalesce(m.display_name, ''), st.decided_at, coalesce(st.comment, ''), st.decided_by is not null and st.decided_by::text = $2
		from approval_steps st left join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
		where st.id = $1 and st.decision <> 'pending'`, stepID, memberID).Scan(&d.Outcome, &d.By, &at, &d.Note, &d.Mine)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if at != nil {
		d.At = *at
	}
	return &d, nil
}
