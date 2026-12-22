package status

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/audit"
)

// «Chiedi un aggiornamento al PM» (PMO sulla scheda «Stato»; migrazione: nessuna).
//
// Chi segue il progetto (o la richiesta) senza scriverne gli status report chiede al PM di aggiornarlo,
// invece di scriverlo al suo posto. La richiesta è un avviso al PM: notifica di tipo «report» con
// payload.event = "update_requested" e, se c'è, la nota in payload.quote; l'elemento è il progetto (o
// la richiesta). È questo il dato da cui il «Da fare» del PM costruisce la sua voce. Destinatari: i
// project manager dell'elemento, altrimenti i demand manager (come i promemoria). La chiede chi prende
// visione dei report (sponsor, PMO, governo del portafoglio) o chi li può scrivere, ma non uno dei
// destinatari. Una seconda richiesta della stessa persona entro un'ora non riparte.

// AskUpdateResult: a chi è andato l'avviso.
type AskUpdateResult struct {
	To []string `json:"to"`
}

// MaxAskNote è la lunghezza massima della nota con cui si chiede un aggiornamento.
const MaxAskNote = 1000

// updateRecipients: i PM dell'elemento (o, se mancano, i demand manager), con i loro nomi.
func updateRecipients(ctx context.Context, tx pgx.Tx, elementID string) (names, members, groups []string, err error) {
	sh, err := engine.Stakeholders(ctx, tx, elementID)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, role := range []string{"project_manager", "demand_manager"} {
		for _, x := range sh {
			if x.Role != role {
				continue
			}
			if x.MemberID != nil {
				members = append(members, *x.MemberID)
			} else if x.GroupID != nil {
				groups = append(groups, *x.GroupID)
			} else {
				continue
			}
			if x.Name != "" && !slices.Contains(names, x.Name) {
				names = append(names, x.Name)
			}
		}
		if len(members)+len(groups) > 0 {
			return names, members, groups, nil
		}
	}
	return names, members, groups, nil
}

// canAskUpdate: chi può chiedere l'aggiornamento (e a chi andrebbe).
func (s *Service) canAskUpdate(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (bool, []string, error) {
	names, members, groups, err := updateRecipients(ctx, tx, elementID)
	if err != nil || len(members)+len(groups) == 0 {
		return false, names, err
	}
	if slices.Contains(members, actor.MemberID) {
		return false, names, nil
	}
	ok, err := s.canAcknowledge(ctx, tx, actor, elementID)
	if err != nil || ok {
		return ok, names, err
	}
	ok, err = s.canEdit(ctx, tx, actor, elementID)
	return ok, names, err
}

// AskUpdate manda al PM l'avviso «aggiorna lo status report», con la nota facoltativa.
func (s *Service) AskUpdate(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*AskUpdateResult, error) {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > MaxAskNote {
		return nil, engine.TooLong("note", MaxAskNote, "nota troppo lunga (massimo %d caratteri)", MaxAskNote)
	}
	ok, names, err := s.canAskUpdate(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		if len(names) == 0 {
			return nil, engine.InvalidCode("validation.report.ask_update_no_manager", "manager", "l'elemento non ha un PM a cui chiedere l'aggiornamento")
		}
		// Chi riceverebbe la richiesta non la manda a sé stesso: non è un permesso che manca (l'amministratore
		// può tutto, engine/by_admin.go), lo stato di avanzamento lo aggiorna direttamente.
		if _, members, _, err := updateRecipients(ctx, tx, el.ID); err != nil {
			return nil, err
		} else if slices.Contains(members, actor.MemberID) {
			return nil, engine.InvalidCode("validation.report.ask_update_self", "element", "l'aggiornamento lo chiederesti a te stesso: aggiorna direttamente lo stato di avanzamento")
		}
		return nil, engine.ErrForbidden
	}
	recent, err := reportsql.New(tx).RecentUpdateRequest(ctx, reportsql.RecentUpdateRequestParams{
		ElementID: el.ID, ActorID: actor.MemberID, Kind: notify.KindReport})
	if err != nil {
		return nil, err
	}
	if recent {
		return nil, engine.InvalidCode("validation.report.ask_update_recent", "element", "hai già chiesto un aggiornamento nell'ultima ora")
	}
	_, members, groups, err := updateRecipients(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReport, ElementID: el.ID, ActorID: actor.MemberID, Members: members, Groups: groups},
		core.UpdateRequestedPayload{Event: "update_requested", Quote: note}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "status_report.ask_update", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		core.AskUpdateAudit{To: names, Note: note != ""}); err != nil {
		return nil, err
	}
	return &AskUpdateResult{To: names}, nil
}
