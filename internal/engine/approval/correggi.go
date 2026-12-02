package approval

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// Correzione di una decisione registrata per errore (verifica di usabilità, G11). L'autorità la
// controlla chi chiama (il modulo governance: presidente o segretario della seduta prima del verbale,
// il presidente con una rettifica dopo). Qui il passo torna «in attesa», come se non fosse mai stato
// deciso; la storia e l'audit conservano la decisione di prima e la motivazione.
//
// Se la decisione aveva chiuso la richiesta, la richiesta torna in attesa: i passi saltati per il
// rifiuto o il rinvio tornano in attesa e l'elemento torna dalla fase dell'esito a quella
// dell'approvazione (engine.RevertOutcome, senza regole di ingresso). Le condizioni del passo si tolgono.
//
// Non si riapre un passo se dopo è stato deciso un passo successivo, se la richiesta è stata ritirata o
// annullata, se l'esito l'ha applicato un modulo (budget, trasferimenti) o se l'elemento è già andato
// oltre la fase dell'esito: lì serve «Correggi la fase» o una nuova richiesta.

// ReopenStep riapre il passo deciso stepID (vedi sopra). reason è obbligatoria.
func (s *Service) ReopenStep(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return engine.Required("reason", "scrivi perché correggi la decisione: resta nella storia")
	}
	var reqID, elementID, reqStatus, decision, subject, stage, policyID string
	var ordinal int
	err := tx.QueryRow(ctx, `select st.request_id, coalesce(rq.element_id::text, ''), rq.status, st.decision, st.ordinal, rq.subject, rq.stage,
		coalesce(rq.policy_id::text, '')
		from approval_steps st join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		where st.id = $1 for update of st, rq`, stepID).Scan(&reqID, &elementID, &reqStatus, &decision, &ordinal, &subject, &stage, &policyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if decision == "pending" || decision == "skipped" {
		return engine.InvalidCode("validation.approval.reopen_not_decided", "step", "il passo non è stato deciso: non c'è niente da correggere")
	}
	var later bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from approval_steps where request_id = $1 and ordinal > $2
		and decision not in ('pending', 'skipped'))`, reqID, ordinal).Scan(&later); err != nil {
		return err
	}
	if later {
		return engine.InvalidCode("validation.approval.reopen_later_decided", "step", "dopo questa decisione ne è stata presa un'altra: la richiesta è già andata avanti")
	}
	back := ""
	switch reqStatus {
	case "pending":
	case "approved", "approved_with_conditions", "rejected", "deferred":
		if _, ok := s.closers[subject]; ok {
			return engine.InvalidCode("validation.approval.reopen_applied", "step", "l'esito di questa approvazione è già stato applicato: non si corregge da qui")
		}
		if elementID != "" && policyID != "" {
			raw, err := requestRules(ctx, tx, reqID, policyID)
			if err != nil {
				return err
			}
			var p Policy
			if err := json.Unmarshal(raw, &p); err != nil {
				return err
			}
			to := map[string]string{"approved": p.Outcomes.Approve, "approved_with_conditions": p.Outcomes.Approve,
				"rejected": p.Outcomes.Reject, "deferred": p.Outcomes.Defer}[reqStatus]
			if to != "" {
				cur, err := s.eng.RevertOutcome(ctx, tx, actor, elementID, to, stage, reason)
				if errors.Is(err, engine.ErrMovedOn) {
					return engine.InvalidParams("validation.approval.reopen_moved_on", "step", map[string]any{"phase": cur},
						"la richiesta è già andata avanti (ora è in «%s»): usa «Correggi la fase»", cur)
				}
				if err != nil {
					return err
				}
				back = cur
			}
		}
		if _, err := tx.Exec(ctx, `update approval_requests set status = 'pending', closed_at = null where id = $1`, reqID); err != nil {
			return err
		}
		if decision == "rejected" || decision == "deferred" {
			// I passi saltati dal rifiuto o dal rinvio tornano in attesa.
			if _, err := tx.Exec(ctx, `update approval_steps set decision = 'pending' where request_id = $1 and decision = 'skipped' and ordinal >= $2`,
				reqID, ordinal); err != nil {
				return err
			}
		}
	default:
		return engine.InvalidCode("validation.approval.reopen_closed", "step", "la richiesta è stata ritirata o annullata: non c'è niente da correggere")
	}
	if _, err := tx.Exec(ctx, `update approval_steps set decision = 'pending', comment = null, conditions = null, decided_by = null,
		decided_at = null, meeting_id = null where id = $1`, stepID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `delete from approval_conditions where step_id = $1`, stepID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "select approval_refresh_assignees($1)", reqID); err != nil {
		return err
	}
	if elementID != "" {
		added := map[string]any{"request_id": reqID, "stage": stage, "decision": decision, "reason": reason}
		if back != "" {
			added["to"] = back
		}
		if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "reopened", added, nil); err != nil {
			return err
		}
	}
	return audit.Append(ctx, tx, audit.Event{Action: "approval.reopen", EntityType: "approval_step", EntityID: stepID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"request_id": reqID, "element_id": elementID, "decision": decision, "request_status": reqStatus,
			"reason": reason, "back_to": back, "conditions_removed": tag.RowsAffected()}})
}
