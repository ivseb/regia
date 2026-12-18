package reviews

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// phaseNotNeeded è la fase di «non necessaria» del ciclo di partenza delle valutazioni.
const phaseNotNeeded = "Annullata"

// onVariantChanged: un elemento è passato a un'altra variante di processo (per esempio il progetto che da
// standard diventa correttivo). Le valutazioni aperte da una regola della vecchia variante, ancora non concluse,
// che le regole della nuova non aprirebbero (tipo non citato, o condizione falsa) si chiudono come «non più
// necessarie», con la motivazione automatica, l'attività sull'elemento e l'audit. Le concluse non si toccano.
func (s *Service) onVariantChanged(ctx context.Context, tx pgx.Tx, ev engine.VariantChangedEvent) error {
	el := ev.Element
	rows, err := tx.Query(ctx, `select x.element_id::text, t.key, t.id::text, t.name from ext_review x
		join review_types t on t.tenant_id = x.tenant_id and t.id = x.review_type_id
		where coalesce(x.impact_id, x.work_package_id, x.request_id, x.project_id) = $1
		  and x.superseded_by is null and x.stage not in ('concluded','cancelled') and x.opened_by_rule is not null
		order by x.element_id`, el.ID)
	if err != nil {
		return err
	}
	type open struct{ id, key, typeID, name string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (open, error) {
		var o open
		err := r.Scan(&o.id, &o.key, &o.typeID, &o.name)
		return o, err
	})
	if err != nil || len(list) == 0 {
		return err
	}
	// I tipi che le regole della nuova variante aprirebbero su questo elemento.
	var facts engine.Facts
	wanted := map[string]bool{}
	for _, r := range ev.Rules {
		if r.When != "" {
			cond, err := engine.ParseCondition(r.When)
			if err != nil {
				continue
			}
			if facts == nil {
				if facts, err = s.eng.ElementFacts(ctx, tx, el); err != nil {
					return err
				}
			}
			if !cond.Eval(facts) {
				continue
			}
		}
		for _, a := range r.Actions {
			if a.Kind == ActionOpen && a.Ref != "" {
				wanted[a.Ref] = true
			}
		}
	}
	reason := fmt.Sprintf("Non più necessaria: il processo è passato alla variante «%s», che non la richiede.", ev.Process)
	for _, o := range list {
		if wanted[o.key] || wanted[o.typeID] {
			continue
		}
		// In un punto di salvataggio: se il ciclo della valutazione è stato cambiato e non ha la fase
		// «Annullata», la valutazione resta com'è e il cambio di variante va avanti lo stesso.
		sp, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := s.eng.Transition(ctx, sp, ev.Actor, o.id, phaseNotNeeded, reason, engine.TransitionOpts{Rule: true}); err != nil {
			if rbErr := sp.Rollback(ctx); rbErr != nil {
				return fmt.Errorf("valutazione «%s» non più necessaria: %w", o.name, rbErr)
			}
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, ev.Actor.MemberID, "review", "not_needed",
			map[string]any{"type": o.name, "process": ev.Process, "reason": reason}, nil); err != nil {
			return err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "review.not_needed", EntityType: TypeKey, EntityID: o.id,
			ActorAccountID: ev.Actor.AccountID, ActorMemberID: ev.Actor.MemberID, IP: ev.Actor.IP,
			Payload: map[string]any{"type": o.key, "element": el.Key, "process": ev.Process, "reason": reason}}); err != nil {
			return err
		}
	}
	return nil
}
