package lifecycle

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/processsql"
	"regia/internal/engine/notify"
	"regia/internal/engine/process"
	"regia/internal/engine/visibility"
)

// «Ritira la richiesta di approvazione»: chi ha chiesto l'approvazione per
// errore, o il demand manager e il PMO, la ritirano con una motivazione. Il motore delle approvazioni
// chiude la richiesta come annullata (approval.Service.Withdraw); qui la richiesta torna alla fase da cui
// era entrata nella fase di approvazione. Come «Correggi la fase» non è un passaggio del processo: non
// scattano le regole di ingresso, perché la richiesta riprende da dove era, non vi «entra» di nuovo.

// StepBack riporta l'elemento dalla fase phase a quella da cui vi era arrivato l'ultima volta, e
// restituisce il nome della fase di arrivo. Se l'elemento non è più in phase, o la storia non dice da
// dove arrivava, non cambia nulla e restituisce "".
func (s *Service) StepBack(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID, phase, reason string) (string, error) {
	return s.returnTo(ctx, tx, actor, elementID, phase, "", reason)
}

// ReturnForReview è riservato ai moduli che hanno già verificato lo stato e i poteri di revisione.
func (s *Service) ReturnForReview(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID, phase, target, reason string) error {
	back, err := s.returnTo(ctx, tx, actor, elementID, phase, target, reason)
	if err == nil && back == "" {
		return core.Invalid("state", "Il processo non consente il ritorno in preparazione.")
	}
	return err
}
func (s *Service) returnTo(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID, phase, prev, reason string) (string, error) {
	// La lettura riusa il frammento condiviso selectElement e il blocco per aggiornare l'elemento: non è esprimibile come query tipizzata.
	el, err := visibility.ScanElement(tx.QueryRow(ctx, visibility.SelectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", core.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if el.ProcessVersionID == nil || el.StateID == nil || !strings.EqualFold(el.State, phase) {
		return "", nil
	}
	if prev == "" {
		prev, err = processsql.New(tx).PreviousPhaseNameByTime(ctx, processsql.PreviousPhaseNameByTimeParams{ElementID: el.ID, Current: el.State})
		if errors.Is(err, pgx.ErrNoRows) || prev == "" || strings.EqualFold(prev, el.State) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
	}
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return "", err
	}
	target, ok := core.FindState(fl.States, prev)
	if !ok || target.Category == "done" || target.Category == "cancelled" {
		return "", nil
	}
	if err := process.WriteState(ctx, tx, el.ID, target, actor.MemberID); err != nil {
		return "", err
	}
	if err := config.AddActivity(ctx, tx, el.ID, actor.MemberID, "state", "state",
		map[string]any{"name": target.Name, "comment": reason, "withdrawn": true}, map[string]any{"name": el.State}); err != nil {
		return "", err
	}
	if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindPhase, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true, Payload: map[string]any{"from": el.State, "to": target.Name, "comment": reason, "withdrawn": true}}); err != nil {
		return "", err
	}
	return target.Name, nil
}

// StepBackNotify è StepBack, e se la fase è cambiata avvisa i moduli come per un passaggio (le reazioni
// OnTransition): il documento controllato ritirato dalla revisione torna in bozza, e il documento del piano
// documentale che lo segue (pianodoc) torna «da consegnare» invece di restare «consegnato».
func (s *Service) StepBackNotify(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID, phase, reason string) (string, error) {
	to, err := s.StepBack(ctx, tx, actor, elementID, phase, reason)
	if err != nil || to == "" {
		return to, err
	}
	el, err := s.Get(ctx, tx, automation.SystemReader, elementID)
	if err != nil {
		return to, err
	}
	ev := core.TransitionEvent{Element: el, From: phase, To: to, Actor: actor, Comment: reason, System: true}
	for _, fn := range s.Hooks.AfterTransition {
		if err := fn(ctx, tx, ev); err != nil {
			return to, err
		}
	}
	return to, nil
}
