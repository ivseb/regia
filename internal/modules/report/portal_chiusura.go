package report

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
)

// «Non mi serve più» (verifica di usabilità, C16 e C17). Il richiedente ritira la richiesta da solo finché
// il processo glielo lascia (Bozza e Inviata); dalla presa in carico in poi chiede di chiuderla, con il
// motivo, e la decide chi la segue (il demand manager). La richiesta di chiusura è una riga (request_closures)
// da cui nascono: l'avviso e la voce del «Da fare» del demand manager, e la frase sulla pagina del portale
// «Hai chiesto di chiuderla il … — la decide …». Il demand manager la chiude (con il passaggio di
// «Ritirata» del processo, con il motivo del richiedente) o risponde senza chiuderla.

const maxCloseReason = 2000

// CloseAsk è una richiesta di chiusura, aperta o già decisa.
type CloseAsk struct {
	ID         string     `json:"id"`
	At         time.Time  `json:"at"`
	By         string     `json:"by"`
	Reason     string     `json:"reason"`
	Answer     string     `json:"answer,omitempty"` // closed | declined
	AnsweredBy string     `json:"answered_by,omitempty"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
	AnswerNote string     `json:"answer_note,omitempty"`
}

// WithdrawInfo è «Non mi serve più» sulla pagina della richiesta nel portale.
type WithdrawInfo struct {
	// Mode: now = la ritira subito (To è la fase di arrivo); ask = chiede di chiuderla a Decider.
	Mode            string    `json:"mode"`
	To              string    `json:"to,omitempty"`
	CommentRequired bool      `json:"comment_required,omitempty"`
	Decider         string    `json:"decider"`
	Pending         *CloseAsk `json:"pending,omitempty"`
	// Last: l'ultima richiesta di chiusura già decisa (di solito respinta), per dire che cosa è stato risposto.
	Last *CloseAsk `json:"last,omitempty"`
}

// cancelledStates: i nomi delle fasi «annullata» (Respinta, Ritirata…) del processo dell'elemento.
func cancelledStates(ctx context.Context, tx pgx.Tx, el *engine.Element) ([]string, error) {
	if el.StateID == nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select o2.name from options o1 join options o2 on o2.tenant_id = o1.tenant_id and o2.option_set_id = o1.option_set_id
		where o1.id = $1 and o2.category = 'cancelled'`, *el.StateID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// isWithdraw: il passaggio è il ritiro («Ritira» verso «Ritirata»), non una respinta o un annullamento.
func isWithdraw(t engine.TransitionView) bool {
	return strings.EqualFold(t.To, "Ritirata") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(t.Label)), "ritira")
}

// CloseTarget: il passaggio con cui chi la segue ritira la richiesta, se da qui c'è.
func CloseTarget(ctx context.Context, tx pgx.Tx, el *engine.Element, trs []engine.TransitionView) (engine.TransitionView, bool, error) {
	cancelled, err := cancelledStates(ctx, tx, el)
	if err != nil {
		return engine.TransitionView{}, false, err
	}
	for _, t := range trs {
		if slices.Contains(cancelled, t.To) && isWithdraw(t) && len(t.Blocked) == 0 {
			return t, true, nil
		}
	}
	return engine.TransitionView{}, false, nil
}

// deciders: chi decide la chiusura (i demand manager della richiesta, persone o gruppi), con i nomi.
func deciders(ctx context.Context, tx pgx.Tx, elementID string) (names, members, groups []string, err error) {
	sh, err := engine.Stakeholders(ctx, tx, elementID)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, x := range sh {
		if x.Role != "demand_manager" {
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
	return names, members, groups, nil
}

func decidersText(names []string) string {
	if len(names) == 0 {
		return "il demand manager"
	}
	return strings.Join(names, ", ")
}

func closeAsks(ctx context.Context, tx pgx.Tx, elementID string) (pending, last *CloseAsk, err error) {
	rows, err := tx.Query(ctx, `select c.id::text, c.created_at, coalesce(m.display_name, ''), c.reason, coalesce(c.answer, ''),
		       coalesce(a.display_name, ''), c.answered_at, c.answer_note
		from request_closures c
		left join members m on m.tenant_id = c.tenant_id and m.id = c.requested_by
		left join members a on a.tenant_id = c.tenant_id and a.id = c.answered_by
		where c.element_id = $1 order by c.created_at desc limit 2`, elementID)
	if err != nil {
		return nil, nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[CloseAsk])
	if err != nil {
		return nil, nil, err
	}
	for i := range list {
		if list[i].AnsweredAt == nil && pending == nil {
			pending = &list[i]
		} else if list[i].AnsweredAt != nil && last == nil {
			last = &list[i]
		}
	}
	return pending, last, nil
}

// withdrawInfo calcola «Non mi serve più» per chi apre la sua richiesta dal portale. Toglie da trs i
// passaggi verso una fase annullata: il pulsante è uno solo, «Non mi serve più».
func (s *Service) withdrawInfo(ctx context.Context, tx pgx.Tx, el *engine.Element, trs []engine.TransitionView) (*WithdrawInfo, []engine.TransitionView, error) {
	if el.TypeKey != requestType || el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return nil, trs, nil
	}
	cancelled, err := cancelledStates(ctx, tx, el)
	if err != nil {
		return nil, nil, err
	}
	names, _, _, err := deciders(ctx, tx, el.ID)
	if err != nil {
		return nil, nil, err
	}
	w := &WithdrawInfo{Decider: decidersText(names)}
	var rest []engine.TransitionView
	for _, t := range trs {
		if slices.Contains(cancelled, t.To) {
			if w.Mode == "" && isWithdraw(t) {
				w.Mode, w.To, w.CommentRequired = "now", t.To, t.CommentRequired
			}
			continue
		}
		rest = append(rest, t)
	}
	if w.Mode == "" {
		w.Mode = "ask"
	}
	if w.Pending, w.Last, err = closeAsks(ctx, tx, el.ID); err != nil {
		return nil, nil, err
	}
	return w, rest, nil
}

// isRequester: la richiesta è di chi la apre (segnalatore o richiedente).
func isRequester(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from elements e where e.id = $2 and `+mineSQL+`)`, actor.MemberID, elementID).Scan(&ok)
	return ok, err
}

// AskClose: il richiedente chiede di chiudere la richiesta (dalla presa in carico in poi).
func (s *Service) AskClose(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, reason string) (*CloseAsk, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != requestType {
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
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.Required("reason", "scrivi perché non ti serve più: lo legge chi decide")
	}
	if len([]rune(reason)) > maxCloseReason {
		return nil, engine.TooLong("reason", maxCloseReason, "motivo troppo lungo (massimo %d caratteri)", maxCloseReason)
	}
	// Se il processo gliela lascia ritirare da solo, lo fa con il passaggio di fase: niente richiesta.
	trs, err := s.eng.Available(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	cancelled, err := cancelledStates(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	for _, t := range trs {
		if slices.Contains(cancelled, t.To) && isWithdraw(t) {
			return nil, engine.InvalidCode("validation.report.close_withdraw_direct", "element", "da questa fase puoi ritirare la richiesta da solo: non serve chiedere")
		}
	}
	names, members, groups, err := deciders(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	var id string
	if err := tx.QueryRow(ctx, `insert into request_closures (tenant_id, element_id, requested_by, reason)
		values (app_tenant(), $1, $2::uuid, $3) on conflict do nothing returning id::text`, el.ID, actor.MemberID, reason).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidCode("validation.report.close_already_asked", "element", "hai già chiesto di chiuderla: attendi la risposta")
		}
		return nil, err
	}
	if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: members, Groups: groups,
		Payload: map[string]any{"event": "close_requested", "quote": reason}}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "demand.close_ask", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"to": names}}); err != nil {
		return nil, err
	}
	pending, _, err := closeAsks(ctx, tx, el.ID)
	return pending, err
}

// AnswerClose: chi la segue chiude la richiesta (answer = "close") o risponde senza chiuderla ("decline").
// L'amministratore decide d'ufficio, con la motivazione (engine/ufficio.go).
func (s *Service) AnswerClose(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, answer, note string) error {
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	var elementID, reason string
	var requestedBy *string
	err := tx.QueryRow(ctx, `select element_id::text, reason, requested_by::text from request_closures where id = $1 and answered_at is null for update`, id).
		Scan(&elementID, &reason, &requestedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.InvalidCode("validation.report.close_answered", "id", "la richiesta di chiusura è già stata decisa")
	}
	if err != nil {
		return err
	}
	el, err := s.eng.Get(ctx, tx, actor, elementID)
	if err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > maxCloseReason {
		return engine.TooLong("note", maxCloseReason, "risposta troppo lunga (massimo %d caratteri)", maxCloseReason)
	}
	names, members, groups, err := deciders(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	mine, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{"demand_manager"})
	if err != nil {
		return err
	}
	if !mine {
		if !engine.ActsAsAdmin(actor) {
			return engine.ErrForbidden
		}
		if answer == "decline" && note == "" {
			return engine.ErrByAdminReason(decidersText(names))
		}
		recipients := members
		for _, g := range groups {
			gm, err := engine.GroupMembers(ctx, tx, g)
			if err != nil {
				return err
			}
			recipients = append(recipients, gm...)
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "demand.close_answer", ElementID: el.ID, InPlaceOf: decidersText(names),
			Members: recipients, Reason: note, NeedReason: true}); err != nil {
			return err
		}
	}
	switch answer {
	case "close":
		trs, err := s.eng.Available(ctx, tx, actor, el)
		if err != nil {
			return err
		}
		target, ok, err := CloseTarget(ctx, tx, el, trs)
		if err != nil {
			return err
		}
		to := target.To
		if !ok {
			return engine.InvalidCode("validation.report.close_not_possible", "element", "da questa fase la richiesta non si chiude con un passaggio: rispondi al richiedente")
		}
		comment := "Ritirata su richiesta del richiedente: " + reason
		if note != "" {
			comment += "\n\n" + note
		}
		if _, err := s.eng.Transition(ctx, tx, actor, el.ID, to, comment, engine.TransitionOpts{}); err != nil {
			return err
		}
	case "decline":
		if note == "" {
			return engine.Required("note", "scrivi che cosa rispondi al richiedente")
		}
	default:
		return engine.InvalidValue("answer", "la risposta è close o decline")
	}
	result := map[string]string{"close": "closed", "decline": "declined"}[answer]
	if _, err := tx.Exec(ctx, `update request_closures set answered_by = $2::uuid, answered_at = now(), answer = $3, answer_note = $4 where id = $1`,
		id, nullIfEmpty(actor.MemberID), result, note); err != nil {
		return err
	}
	if requestedBy != nil {
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: []string{*requestedBy},
			Payload: map[string]any{"event": "close_" + result, "quote": note}}); err != nil {
			return err
		}
	}
	return audit.Append(ctx, tx, audit.Event{Action: "demand.close_answer", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"answer": result}})
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
