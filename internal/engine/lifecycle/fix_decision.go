package lifecycle

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/notify"
	"regia/internal/engine/process"
	"regia/internal/engine/visibility"
)

// «Correggi la decisione»: una decisione di approvazione registrata per
// errore aveva portato l'elemento nella fase dell'esito (per esempio da «Approvazione» a «Pianificazione»).
// Il motore delle approvazioni riapre il passo; qui l'elemento torna nella fase dell'approvazione. Come
// «Correggi la fase» non è un passaggio del processo: non scattano le regole di ingresso né le reazioni
// dei moduli, e la storia lo segna come correzione con la motivazione.

// ErrMovedOn: l'elemento non è più nella fase dell'esito (qualcuno l'ha già fatto andare avanti).
var ErrMovedOn = errors.New("l'elemento non è più nella fase dell'esito")

// RevertOutcome riporta l'elemento dalla fase from (l'esito) alla fase to (quella dell'approvazione).
// Restituisce ErrMovedOn, con la fase attuale, se l'elemento non è più in from.
func (s *Service) RevertOutcome(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID, from, to, reason string) (string, error) {
	// selectElement è il frammento di lettura condiviso con il resto del nucleo: resta testuale qui.
	el, err := visibility.ScanElement(tx.QueryRow(ctx, visibility.SelectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", core.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if el.ProcessVersionID == nil || el.StateID == nil {
		return "", nil
	}
	if strings.EqualFold(el.State, to) {
		return el.State, nil // già lì: niente da fare
	}
	if !strings.EqualFold(el.State, from) {
		return el.State, ErrMovedOn
	}
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return "", err
	}
	target, ok := core.FindState(fl.States, to)
	if !ok {
		return el.State, ErrMovedOn
	}
	if err := process.WriteState(ctx, tx, el.ID, target, actor.MemberID); err != nil {
		return "", err
	}
	if err := config.AddActivity(ctx, tx, el.ID, actor.MemberID, "state", "state",
		config.PhaseCorrectedAdded{Name: target.Name, Comment: reason, Corrected: true}, config.PhaseCorrectedRemoved{Name: el.State}); err != nil {
		return "", err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindPhase, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true}, config.PhaseCorrectedNotice{From: el.State, To: target.Name, Corrected: true}); err != nil {
		return "", err
	}
	return target.Name, nil
}
