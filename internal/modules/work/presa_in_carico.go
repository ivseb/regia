package work

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// «Prendi in carico» ha un significato solo (verifica di usabilità, G14): sulla richiesta inviata
// il passaggio che la prende in carico (da «Inviata» a «Triage», o quello che il processo chiama
// «Prendi in carico») assegna anche il Responsabile a chi lo fa, se non c'è già. Per la sola
// assegnazione, senza cambiare fase, c'è «Seguo io» nell'elenco delle richieste.
func (s *Service) takeOnTriage(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.System || ev.Actor.MemberID == "" || ev.Element.TypeKey != RequestType {
		return nil
	}
	label := strings.EqualFold(strings.TrimSpace(ev.Transition.Label), "Prendi in carico")
	if !label {
		t, err := engine.LoadType(ctx, tx, ev.Element.TypeKey)
		if err != nil {
			return err
		}
		if !engine.IsTakeStep(ev.From, ev.To, t.States) {
			return nil
		}
	}
	var has bool
	if err := tx.QueryRow(ctx, `select assignee_id is not null from elements where id = $1`, ev.Element.ID).Scan(&has); err != nil || has {
		return err
	}
	el := *ev.Element
	el.AssigneeID = nil
	return s.setAssignee(ctx, tx, ev.Actor, &el, ev.Actor.MemberID, 0)
}
