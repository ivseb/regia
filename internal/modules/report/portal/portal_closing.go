package portal

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// «Non mi serve più». Il richiedente ritira la richiesta da solo finché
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
	return portalsql.New(tx).CancelledStates(ctx, *el.StateID)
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
	rows, err := portalsql.New(tx).CloseAsks(ctx, elementID)
	if err != nil {
		return nil, nil, err
	}
	list := make([]CloseAsk, len(rows))
	for i, r := range rows {
		list[i] = CloseAsk{ID: r.ID, At: r.CreatedAt, By: r.RequestedBy, Reason: r.Reason, Answer: r.Answer, AnsweredBy: r.AnsweredBy,
			AnsweredAt: r.AnsweredAt, AnswerNote: r.AnswerNote}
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
	if el.TypeKey != core.RequestType || el.StateCategory == "done" || el.StateCategory == "cancelled" {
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
	return portalsql.New(tx).IsRequester(ctx, portalsql.IsRequesterParams{ElementID: elementID, MemberID: actor.MemberID})
}

// AskClose: il richiedente chiede di chiudere la richiesta (dalla presa in carico in poi).
func (s *Service) AskClose(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, reason string) (*CloseAsk, error) {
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
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.Required("reason", "scrivi perché non ti serve più: lo legge chi decide")
	}
	if len([]rune(reason)) > maxCloseReason {
		return nil, engine.TooLong("reason", maxCloseReason, "motivo troppo lungo (massimo %d caratteri)", maxCloseReason)
	}
	// Se il processo gliela lascia ritirare da solo, lo fa con il passaggio di fase: niente richiesta.
	trs, err := s.Eng.Available(ctx, tx, actor, el)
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
	if _, err := portalsql.New(tx).AskClose(ctx, portalsql.AskCloseParams{ElementID: el.ID, RequestedBy: actor.MemberID, Reason: reason}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidCode("validation.report.close_already_asked", "element", "hai già chiesto di chiuderla: attendi la risposta")
		}
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: members, Groups: groups},
		referentNotice{Event: "close_requested", Quote: reason}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "demand.close_ask", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, recipientsAudit{To: names}); err != nil {
		return nil, err
	}
	pending, _, err := closeAsks(ctx, tx, el.ID)
	return pending, err
}

// authorizeCloseAnswer verifica che risponda chi segue la richiesta; l'amministratore passa d'ufficio, con motivazione e traccia.
func (s *Service) authorizeCloseAnswer(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, answer, note string) error {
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
	return nil
}

// applyCloseAnswer esegue la risposta: la chiusura passa dal primo passaggio utile, il rifiuto vuole una nota.
func (s *Service) applyCloseAnswer(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, open portalsql.OpenCloseRow, answer, note string) error {
	switch answer {
	case "close":
		trs, err := s.Eng.Available(ctx, tx, actor, el)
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
		comment := "Ritirata su richiesta del richiedente: " + open.Reason
		if note != "" {
			comment += "\n\n" + note
		}
		if _, err := s.Eng.Transition(ctx, tx, actor, el.ID, to, comment, engine.TransitionOpts{}); err != nil {
			return err
		}
	case "decline":
		if note == "" {
			return engine.Required("note", "scrivi che cosa rispondi al richiedente")
		}
	default:
		return engine.InvalidValue("answer", "la risposta è close o decline")
	}
	return nil
}

// AnswerClose: chi la segue chiude la richiesta (answer = "close") o risponde senza chiuderla ("decline").
// L'amministratore decide d'ufficio, con la motivazione (engine/by_admin.go).
func (s *Service) AnswerClose(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, answer, note string) error {
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	q := portalsql.New(tx)
	open, err := q.OpenClose(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.InvalidCode("validation.report.close_answered", "id", "la richiesta di chiusura è già stata decisa")
	}
	if err != nil {
		return err
	}
	el, err := s.Eng.Get(ctx, tx, actor, open.ElementID)
	if err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > maxCloseReason {
		return engine.TooLong("note", maxCloseReason, "risposta troppo lunga (massimo %d caratteri)", maxCloseReason)
	}
	if err := s.authorizeCloseAnswer(ctx, tx, actor, el, answer, note); err != nil {
		return err
	}
	if err := s.applyCloseAnswer(ctx, tx, actor, el, open, answer, note); err != nil {
		return err
	}
	result := map[string]string{"close": "closed", "decline": "declined"}[answer]
	if err := q.AnswerClose(ctx, portalsql.AnswerCloseParams{ID: id, AnsweredBy: sqlval.OptionalString(actor.MemberID), Answer: result, AnswerNote: note}); err != nil {
		return err
	}
	if open.RequestedBy != nil {
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: []string{*open.RequestedBy}},
			referentNotice{Event: "close_" + result, Quote: note}); err != nil {
			return err
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "demand.close_answer", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, closeAnswerAudit{Answer: result})
}
