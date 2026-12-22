package lifecycle

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/processsql"
	"regia/internal/engine/process"
)

// confirmOf dice se il passaggio chiede conferma e di che tipo (vuoto = no).
func confirmOf(w *core.Workflow, states []core.State, tr core.Transition) string {
	switch tr.Confirm {
	case process.ConfirmNone:
		return ""
	case "":
	default:
		return tr.Confirm
	}
	target, ok := core.FindState(states, tr.To)
	if !ok {
		return ""
	}
	switch target.Category {
	case "cancelled":
		return process.ConfirmCancel
	case "done":
		if !leavesPhase(w, target.Name) {
			return process.ConfirmClose
		}
	}
	return ""
}

// previousPhase è la fase da cui l'elemento è entrato in quella attuale, dalla storia (vuoto se non si sa).
func previousPhase(ctx context.Context, tx pgx.Tx, elementID, current string) (string, error) {
	prev, err := processsql.New(tx).PreviousPhaseName(ctx, processsql.PreviousPhaseNameParams{ElementID: elementID, Current: current})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return prev, err
}

// resolveBack restituisce i passaggi del processo con la fase di arrivo vera per quelli «back»: la fase
// da cui l'elemento era arrivato, se esiste ancora, non è finale né fuori percorso e non è quella attuale.
func resolveBack(ctx context.Context, tx pgx.Tx, el *core.Element, fl *core.Flow, from core.State) ([]core.Transition, error) {
	out := make([]core.Transition, 0, len(fl.W.Transitions))
	prev := ""
	asked := false
	for _, tr := range fl.W.Transitions {
		if tr.Back && tr.StartsFrom(from) {
			if !asked {
				p, err := previousPhase(ctx, tx, el.ID, from.Name)
				if err != nil {
					return nil, err
				}
				prev, asked = p, true
			}
			if st, ok := core.FindState(fl.States, prev); ok && st.ID != from.ID && !st.OffPath && st.Category != "done" && st.Category != "cancelled" {
				tr.To = st.Name
			}
		}
		out = append(out, tr)
	}
	return out, nil
}

// findIn è Workflow.find su una lista di passaggi già risolta.
func findIn(list []core.Transition, from core.State, to string) []core.Transition {
	var out []core.Transition
	for _, t := range list {
		if strings.EqualFold(t.To, to) && t.StartsFrom(from) {
			out = append(out, t)
		}
	}
	return out
}
