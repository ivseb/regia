package approval

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
)

// stepViews legge i passi di una richiesta e dice all'attore quali può decidere e chi li può firmare.
func stepViews(ctx context.Context, tx pgx.Tx, actor engine.Actor, req RequestView, elementID string, selfRequested bool) ([]StepView, error) {
	stepRows, err := approvalsql.New(tx).StepViews(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	steps := make([]StepView, len(stepRows))
	for j, r := range stepRows {
		steps[j] = StepView{ID: r.ID, Ordinal: int(r.Ordinal), Approver: r.Approver, Decision: r.Decision, Comment: r.Comment, Conditions: r.Conditions,
			DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt, InlineDecision: r.InlineDecision, ClimbedFrom: r.ClimbedFrom, ClimbedFromUnit: r.ClimbedFromUnit}
	}
	if req.Status == "pending" {
		active := 0
		for _, st := range steps {
			if st.Decision == "pending" && (active == 0 || st.Ordinal < active) {
				active = st.Ordinal
			}
		}
		for j := range steps {
			if steps[j].Decision != "pending" {
				continue
			}
			if elementID != "" {
				if steps[j].Eligible, err = pendingSigners(ctx, tx, steps[j].ID); err != nil {
					return nil, err
				}
			}
			if steps[j].Ordinal == active {
				if err := decidable(ctx, tx, actor, &steps[j], selfRequested); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := fillSignatures(ctx, tx, actor, steps); err != nil {
		return nil, err
	}
	return steps, nil
}

// decidable dice se l'attore può decidere il passo attivo, per conto di chi e, se no, perché.
// Chi ha chiesto l'approvazione non decide, salvo la decisione d'ufficio di chi amministra.
func decidable(ctx context.Context, tx pgx.Tx, actor engine.Actor, st *StepView, selfRequested bool) error {
	ok, from, why, err := mayDecideWhy(ctx, tx, st.ID, actor.MemberID)
	if err != nil {
		return err
	}
	st.CanDecide = ok && !selfRequested
	st.NotYou = why
	if ok && selfRequested {
		st.NotYou = ExcludedRequested
	}
	if st.CanDecide {
		st.OnBehalfOf, err = delegatorName(ctx, tx, from)
		return err
	}
	if AdminDecides(actor) {
		// Decisione d'ufficio (Decide): l'interfaccia lo dice prima di far decidere.
		st.CanDecide, st.ByAdmin = true, true
	}
	return nil
}

// staleScope toglie i comandi di firma quando il perimetro dell'elemento non è più valido.
// Il ritiro resta disponibile a chi ha inviato la richiesta e agli amministratori.
func staleScope(ctx context.Context, tx pgx.Tx, reqs []RequestView, elementID string) error {
	if elementID == "" || len(reqs) == 0 {
		return nil
	}
	stale, err := approvalsql.New(tx).ScopeReviewPending(ctx, &elementID)
	if err != nil || !stale {
		return err
	}
	for i := range reqs {
		if reqs[i].Status == "pending" && reqs[i].Stage == "In autorizzazione" {
			for j := range reqs[i].Steps {
				st := &reqs[i].Steps[j]
				st.CanDecide = false
				st.ByAdmin = false
			}
		}
	}
	return nil
}
