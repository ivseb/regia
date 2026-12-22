package reviews

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/audit"
)

// phaseNotNeeded è la fase di «non necessaria» del ciclo di partenza delle valutazioni.
const phaseNotNeeded = "Annullata"

// notNeededActivity e notNeededAudit sono il racconto di «non più necessaria» sull'elemento e nel registro.
type notNeededActivity struct {
	Type    string `json:"type"`
	Process string `json:"process"`
	Reason  string `json:"reason"`
}

type notNeededAudit struct {
	Type    string `json:"type"`
	Element string `json:"element"`
	Process string `json:"process"`
	Reason  string `json:"reason"`
}

// onVariantChanged: un elemento è passato a un'altra variante di processo (per esempio il progetto che da
// standard diventa correttivo). Le valutazioni aperte da una regola della vecchia variante, ancora non concluse,
// che le regole della nuova non aprirebbero (tipo non citato, o condizione falsa) si chiudono come «non più
// necessarie», con la motivazione automatica, l'attività sull'elemento e l'audit. Le concluse non si toccano.
func (s *Service) onVariantChanged(ctx context.Context, tx pgx.Tx, ev engine.VariantChangedEvent) error {
	el := ev.Element
	list, err := reviewsql.New(tx).OpenReviewsOfSubject(ctx, el.ID)
	if err != nil || len(list) == 0 {
		return err
	}
	wanted, err := s.variantWantedTypes(ctx, tx, ev)
	if err != nil {
		return err
	}
	reason := fmt.Sprintf("Non più necessaria: il processo è passato alla variante «%s», che non la richiede.", ev.Process)
	for _, o := range list {
		if wanted[o.Key] || wanted[o.TypeID] {
			continue
		}
		// In un punto di salvataggio: se il ciclo della valutazione è stato cambiato e non ha la fase
		// «Annullata», la valutazione resta com'è e il cambio di variante va avanti lo stesso.
		sp, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := s.eng.Transition(ctx, sp, ev.Actor, o.ID, phaseNotNeeded, reason, engine.TransitionOpts{Rule: true}); err != nil {
			if rbErr := sp.Rollback(ctx); rbErr != nil {
				return fmt.Errorf("valutazione «%s» non più necessaria: %w", o.Name, rbErr)
			}
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, ev.Actor.MemberID, "review", "not_needed",
			notNeededActivity{Type: o.Name, Process: ev.Process, Reason: reason}, nil); err != nil {
			return err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "review.not_needed", EntityType: TypeKey, EntityID: o.ID,
			ActorAccountID: ev.Actor.AccountID, ActorMemberID: ev.Actor.MemberID, IP: ev.Actor.IP},
			notNeededAudit{Type: o.Key, Element: el.Key, Process: ev.Process, Reason: reason}); err != nil {
			return err
		}
	}
	return nil
}

// variantWantedTypes elenca i tipi di valutazione che le regole della nuova variante aprirebbero sull'elemento (condizione vera sui suoi fatti).
func (s *Service) variantWantedTypes(ctx context.Context, tx pgx.Tx, ev engine.VariantChangedEvent) (map[string]bool, error) {
	el := ev.Element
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
					return nil, err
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
	return wanted, nil
}
