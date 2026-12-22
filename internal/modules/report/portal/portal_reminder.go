package portal

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/modules/report/status"
	"regia/internal/platform/audit"
)

// «Sollecita». Il richiedente che aspetta manda un avviso a chi segue la richiesta (i demand
// manager, persone o gruppi), con un messaggio facoltativo. Come «Chiedi un aggiornamento» è una notifica (tipo
// «referent», evento «follow_nudge», messaggio in payload.quote) e il limite di uno al giorno si legge dalle notifiche
// già mandate dalla stessa persona: niente tabelle nuove.

// nudgeEvery: tra due solleciti della stessa richiesta.
const nudgeEvery = 24 * time.Hour

// NudgeInfo è «Sollecita» sulla pagina della richiesta nel portale.
type NudgeInfo struct {
	// To: a chi andrebbe l'avviso.
	To []string `json:"to"`
	// Last: l'ultimo sollecito mandato (se c'è): il prossimo non prima di un giorno dopo.
	Last *time.Time `json:"last,omitempty"`
}

// NudgeResult: a chi è andato il sollecito.
type NudgeResult struct {
	To []string `json:"to"`
}

func lastNudge(ctx context.Context, tx pgx.Tx, elementID, memberID string) (*time.Time, error) {
	return portalsql.New(tx).LastNudge(ctx, portalsql.LastNudgeParams{ElementID: elementID, ActorID: memberID, Kind: notify.KindReferent})
}

// nudgeInfo: «Sollecita» per chi apre la richiesta; nil se non c'è nessuno a cui scrivere.
func nudgeInfo(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (*NudgeInfo, error) {
	names, members, groups, err := deciders(ctx, tx, elementID)
	if err != nil || len(members)+len(groups) == 0 {
		return nil, err
	}
	n := &NudgeInfo{To: names}
	if n.To == nil {
		n.To = []string{}
	}
	if n.Last, err = lastNudge(ctx, tx, elementID, actor.MemberID); err != nil {
		return nil, err
	}
	return n, nil
}

// Nudge manda il sollecito a chi segue la richiesta, con il messaggio facoltativo.
func (s *Service) Nudge(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*NudgeResult, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != core.RequestType {
		return nil, engine.ErrNotFound
	}
	mine, err := isRequester(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !mine {
		return nil, engine.ErrForbidden
	}
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return nil, engine.InvalidCode("validation.report.close_already_closed", "element", "la richiesta è già chiusa")
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > status.MaxAskNote {
		return nil, engine.TooLong("note", status.MaxAskNote, "messaggio troppo lungo (massimo %d caratteri)", status.MaxAskNote)
	}
	names, members, groups, err := deciders(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if len(members)+len(groups) == 0 {
		return nil, engine.InvalidCode("validation.report.nudge_no_follower", "element", "la richiesta non ha ancora chi la segue: ti avviseremo quando viene presa in carico")
	}
	last, err := lastNudge(ctx, tx, el.ID, actor.MemberID)
	if err != nil {
		return nil, err
	}
	if last != nil && time.Since(*last) < nudgeEvery {
		return nil, engine.InvalidCode("validation.report.nudge_recent", "element", "hai già sollecitato nelle ultime 24 ore: riprova domani")
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: members, Groups: groups},
		eventNotice{Event: "follow_nudge", Quote: note}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "demand.nudge", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, nudgeAudit{To: names, Note: note != ""}); err != nil {
		return nil, err
	}
	return &NudgeResult{To: names}, nil
}
