package approval

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/platform/audit"
)

// Correzione di una decisione registrata per errore. L'autorità la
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
	q := approvalsql.New(tx)
	locked, err := q.LockStepForDecision(ctx, stepID)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	reqID, elementID, reqStatus, decision, stage := locked.RequestID, locked.ElementID, locked.Status, locked.Decision, locked.Stage
	ordinal := locked.Ordinal
	if decision == "pending" || decision == "skipped" {
		return engine.InvalidCode("validation.approval.reopen_not_decided", "step", "il passo non è stato deciso: non c'è niente da correggere")
	}
	later, err := q.HasLaterDecided(ctx, approvalsql.HasLaterDecidedParams{RequestID: reqID, Ordinal: ordinal})
	if err != nil {
		return err
	}
	if later {
		return engine.InvalidCode("validation.approval.reopen_later_decided", "step", "dopo questa decisione ne è stata presa un'altra: la richiesta è già andata avanti")
	}
	back, err := s.reopenRequest(ctx, tx, q, actor, locked, reason)
	if err != nil {
		return err
	}
	if err := q.ClearStepDecision(ctx, stepID); err != nil {
		return err
	}
	removed, err := q.DeleteStepConditions(ctx, stepID)
	if err != nil {
		return err
	}
	if err := q.RefreshAssignees(ctx, reqID); err != nil {
		return err
	}
	if elementID != "" {
		added := reopenedActivity{RequestID: reqID, Stage: stage, Decision: decision, Reason: reason, To: back}
		if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "reopened", added, nil); err != nil {
			return err
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.reopen", EntityType: "approval_step", EntityID: stepID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		reopenPayload{RequestID: reqID, ElementID: elementID, Decision: decision, RequestStatus: reqStatus,
			Reason: reason, BackTo: back, ConditionsRemoved: removed})
}

// reopenRequest riporta indietro l'esito già applicato alla richiesta e la riapre; restituisce la fase in cui
// l'elemento è tornato (vuota se non c'era niente da annullare).
func (s *Service) reopenRequest(ctx context.Context, tx pgx.Tx, q *approvalsql.Queries, actor engine.Actor,
	locked approvalsql.LockStepForDecisionRow, reason string) (string, error) {
	reqID, elementID, reqStatus, decision, subject, stage, policyID := locked.RequestID, locked.ElementID, locked.Status, locked.Decision, locked.Subject, locked.Stage, locked.PolicyID
	ordinal := locked.Ordinal
	back := ""
	switch reqStatus {
	case "pending":
	case "approved", "approved_with_conditions", "rejected", "deferred":
		if _, ok := s.closers[subject]; ok {
			return "", engine.InvalidCode("validation.approval.reopen_applied", "step", "l'esito di questa approvazione è già stato applicato: non si corregge da qui")
		}
		if elementID != "" && policyID != "" {
			cur, err := s.revertAppliedOutcome(ctx, tx, actor, reqID, elementID, policyID, reqStatus, stage, reason)
			if err != nil {
				return "", err
			}
			back = cur
		}
		if err := q.ReopenRequest(ctx, reqID); err != nil {
			return "", err
		}
		if decision == "rejected" || decision == "deferred" {
			// I passi saltati dal rifiuto o dal rinvio tornano in attesa.
			if err := q.RestoreSkippedSteps(ctx, approvalsql.RestoreSkippedStepsParams{RequestID: reqID, Ordinal: ordinal}); err != nil {
				return "", err
			}
		}
	default:
		return "", engine.InvalidCode("validation.approval.reopen_closed", "step", "la richiesta è stata ritirata o annullata: non c'è niente da correggere")
	}
	return back, nil
}

// revertAppliedOutcome annulla il passaggio di fase che l'esito della politica aveva prodotto sull'elemento.
func (s *Service) revertAppliedOutcome(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, elementID, policyID, reqStatus, stage, reason string) (string, error) {
	raw, err := requestRules(ctx, tx, reqID, policyID)
	if err != nil {
		return "", err
	}
	var p Policy
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", err
	}
	to := map[string]string{"approved": p.Outcomes.Approve, "approved_with_conditions": p.Outcomes.Approve,
		"rejected": p.Outcomes.Reject, "deferred": p.Outcomes.Defer}[reqStatus]
	if to == "" {
		return "", nil
	}
	cur, err := s.eng.RevertOutcome(ctx, tx, actor, elementID, to, stage, reason)
	if errors.Is(err, engine.ErrMovedOn) {
		return "", engine.InvalidParams("validation.approval.reopen_moved_on", "step", map[string]any{"phase": cur},
			"la richiesta è già andata avanti (ora è in «%s»): usa «Correggi la fase»", cur)
	}
	if err != nil {
		return "", err
	}
	return cur, nil
}
