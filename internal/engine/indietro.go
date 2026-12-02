package engine

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Tornare indietro e passaggi importanti (verifica di usabilità, G3 e G13).
//
//   - Conferma: i passaggi che avviano il lavoro, chiudono senza ritorno, annullano o respingono
//     chiedono conferma nell'interfaccia, con una frase su cosa succede. Il processo lo dice con
//     «confirm» sul passaggio; senza, il motore lo ricava dalla fase di arrivo: un annullamento, o una
//     fase finale da cui il processo non fa uscire. I passaggi che si annullano con un altro passaggio
//     (una storia chiusa che si riapre) non disturbano.
//   - Ritorno alla fase precedente: un passaggio con «back» (per esempio «Riprendi» da Sospesa) porta
//     alla fase da cui l'elemento era entrato in quella attuale, non a una fase fissa. La fase scritta
//     nel passaggio resta di riserva, per gli elementi senza storia o se quella fase non c'è più.

// Valori di Transition.Confirm.
const (
	ConfirmStart  = "start"
	ConfirmClose  = "close"
	ConfirmCancel = "cancel"
	ConfirmReject = "reject"
	ConfirmNone   = "none"
)

func validConfirm(v string) bool {
	switch v {
	case "", ConfirmStart, ConfirmClose, ConfirmCancel, ConfirmReject, ConfirmNone:
		return true
	}
	return false
}

// confirmOf dice se il passaggio chiede conferma e di che tipo (vuoto = no).
func confirmOf(w *Workflow, states []State, tr Transition) string {
	switch tr.Confirm {
	case ConfirmNone:
		return ""
	case "":
	default:
		return tr.Confirm
	}
	target, ok := findState(states, tr.To)
	if !ok {
		return ""
	}
	switch target.Category {
	case "cancelled":
		return ConfirmCancel
	case "done":
		if !leavesPhase(w, target.Name) {
			return ConfirmClose
		}
	}
	return ""
}

// previousPhase è la fase da cui l'elemento è entrato in quella attuale, dalla storia (vuoto se non si sa).
func previousPhase(ctx context.Context, tx pgx.Tx, elementID, current string) (string, error) {
	var prev string
	err := tx.QueryRow(ctx, `select coalesce(removed->>'name', '') from activities
		where element_id = $1 and kind = 'state' and lower(added->>'name') = lower($2)
		order by created_at desc, id desc limit 1`, elementID, current).Scan(&prev)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return prev, err
}

// resolveBack restituisce i passaggi del processo con la fase di arrivo vera per quelli «back»: la fase
// da cui l'elemento era arrivato, se esiste ancora, non è finale né fuori percorso e non è quella attuale.
func resolveBack(ctx context.Context, tx pgx.Tx, el *Element, fl *flow, from State) ([]Transition, error) {
	out := make([]Transition, 0, len(fl.w.Transitions))
	prev := ""
	asked := false
	for _, tr := range fl.w.Transitions {
		if tr.Back && tr.startsFrom(from) {
			if !asked {
				p, err := previousPhase(ctx, tx, el.ID, from.Name)
				if err != nil {
					return nil, err
				}
				prev, asked = p, true
			}
			if st, ok := findState(fl.states, prev); ok && st.ID != from.ID && !st.OffPath && st.Category != "done" && st.Category != "cancelled" {
				tr.To = st.Name
			}
		}
		out = append(out, tr)
	}
	return out, nil
}

// findIn è Workflow.find su una lista di passaggi già risolta.
func findIn(list []Transition, from State, to string) []Transition {
	var out []Transition
	for _, t := range list {
		if strings.EqualFold(t.To, to) && t.startsFrom(from) {
			out = append(out, t)
		}
	}
	return out
}
