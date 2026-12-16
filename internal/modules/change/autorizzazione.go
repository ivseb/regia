package change

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
)

// onTransition reagisce ai passaggi di fase del change.
func (s *Service) onTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != TypeKey {
		return nil
	}
	switch ev.To {
	case PhaseInAuthorization:
		id, err := s.rowFor(ctx, tx, ev.Element)
		if err != nil {
			return err
		}
		return beginScope(ctx, tx, id, ev.Actor.MemberID)
	case PhaseAuthorized:
		if ev.From == PhaseInAuthorization {
			if err := guardScope(ctx, tx, ev.Element.ID, PolicyStage); err != nil {
				return err
			}
		}
		return s.authorize(ctx, tx, ev)
	case PhaseRejected, PhaseCancelled:
		id, err := s.rowFor(ctx, tx, ev.Element)
		if err != nil {
			return err
		}
		reason := ev.To
		if ev.Comment != "" {
			reason += ": " + ev.Comment
		}
		return devsecops.ClearChangeAuthorized(ctx, tx, ev.Actor, id, reason)
	case PhaseObserving:
		return s.seedVerifications(ctx, tx, ev)
	case PhaseRolledBack:
		return s.setOutcome(ctx, tx, ev.Element, OutcomeRolledBack)
	}
	return nil
}

// authorize segna l'autorizzazione sull'anagrafica con la via giusta.
func (s *Service) authorize(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	id, err := s.rowFor(ctx, tx, ev.Element)
	if err != nil {
		return err
	}
	via, ref, err := s.viaOf(ctx, tx, ev)
	if err != nil {
		return err
	}
	return devsecops.SetChangeAuthorized(ctx, tx, ev.Actor, id, via, ref)
}

// viaOf: dal passaggio senza approvazione il modello standard; dopo un'approvazione, chi ha deciso per ultimo:
// un organo «cab» (CAB), un organo «cab_emergency» o «cab_emergenza» (CAB ristretto), un ruolo o una persona
// (responsabile). Il riferimento è il modello (campo modello_standard) o la richiesta di approvazione, o la
// seduta se la decisione è stata presa in seduta.
func (s *Service) viaOf(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) (via, ref string, err error) {
	if ev.From != PhaseInAuthorization {
		// «Autorizza con il modello standard». Se un amministratore ha scavalcato il controllo del modello,
		// l'autorizzazione è la sua (responsabile), non un modello che non vale.
		model, _ := ev.Element.Fields[FieldModel].(string)
		if ev.Overridden {
			if ok, _, err := ModelCheck(ctx, tx, ev.Element); err != nil {
				return "", "", err
			} else if !ok {
				return devsecops.ChangeViaResponsabile, "", nil
			}
		}
		return devsecops.ChangeViaStandard, model, nil
	}
	var bodyKind *string
	var requestID string
	var meeting *string
	err = tx.QueryRow(ctx, `select rq.id::text, st.meeting_id::text, b.kind
		from approval_requests rq
		join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id
		left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
		where rq.element_id = $1 and rq.stage = $2 and rq.status in ('approved', 'approved_with_conditions')
		  and st.decision in ('approved', 'approved_with_conditions')
		order by rq.requested_at desc, st.decided_at desc nulls last limit 1`, ev.Element.ID, PolicyStage).Scan(&requestID, &meeting, &bodyKind)
	if errors.Is(err, pgx.ErrNoRows) {
		return devsecops.ChangeViaResponsabile, "", nil
	}
	if err != nil {
		return "", "", err
	}
	ref = "approvazione:" + requestID
	if meeting != nil {
		ref = "seduta:" + *meeting
	}
	switch deref(bodyKind) {
	case "cab_emergency", "cab_emergenza":
		return devsecops.ChangeViaCABRistretto, ref, nil
	case "cab":
		return devsecops.ChangeViaCAB, ref, nil
	}
	return devsecops.ChangeViaResponsabile, ref, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// setOutcome scrive l'esito del change (per nome dell'opzione) con la versione appena letta.
func (s *Service) setOutcome(ctx context.Context, tx pgx.Tx, el *engine.Element, outcome string) error {
	cur, err := s.eng.Get(ctx, tx, engine.SystemReader, el.ID)
	if err != nil {
		return err
	}
	_, err = s.eng.Update(ctx, tx, sysActor, el.ID, engine.UpdateInput{Version: cur.Version, Fields: map[string]any{FieldOutcome: outcome}})
	if err != nil {
		return fmt.Errorf("esito del change %s: %w", el.Key, err)
	}
	return nil
}
