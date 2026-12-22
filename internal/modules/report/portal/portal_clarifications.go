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

// Chiarimenti tra chi segue la richiesta e il richiedente.
//
//   - «Chiedi un chiarimento» (kind ask): in qualsiasi fase, chi la segue (demand manager, PMO, project manager,
//     amministratore d'ufficio) scrive una domanda; il richiedente la trova in cima alla pagina del portale con il
//     campo per rispondere e ne riceve l'avviso. La risposta arriva a chi ha chiesto.
//   - Il rimando in bozza (kind return): la domanda di «Rimanda indietro» è il commento del passaggio; il
//     richiedente scrive la risposta quando reinvia la richiesta e le due cose restano sulla richiesta.

const maxClarify = 2000

// Clarification è una domanda con la sua risposta (se c'è).
type Clarification struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"` // ask | return
	Question   string     `json:"question"`
	AskedBy    string     `json:"asked_by"`
	AskedAt    time.Time  `json:"asked_at"`
	Answer     string     `json:"answer,omitempty"`
	AnsweredBy string     `json:"answered_by,omitempty"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
}

// ClarifyView è l'elenco dei chiarimenti di una richiesta per chi la segue dalla pagina interna.
type ClarifyView struct {
	Items  []Clarification `json:"items"`
	CanAsk bool            `json:"can_ask"`
	// To: chi riceve la domanda (il richiedente e chi ha aperto la richiesta).
	To []string `json:"to"`
}

func clarifications(ctx context.Context, tx pgx.Tx, elementID string) ([]Clarification, error) {
	rows, err := portalsql.New(tx).Clarifications(ctx, elementID)
	if err != nil {
		return nil, err
	}
	out := make([]Clarification, len(rows))
	for i, r := range rows {
		out[i] = Clarification(r)
	}
	return out, nil
}

// requesters: chi ha aperto la richiesta (segnalatore e richiedenti), per avvisarli.
func requesters(ctx context.Context, tx pgx.Tx, elementID string) (ids, names []string, err error) {
	rows, err := portalsql.New(tx).Requesters(ctx, elementID)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		ids, names = append(ids, r.ID), append(names, r.DisplayName)
	}
	return ids, names, nil
}

// canAskClarify: chi segue la richiesta (demand manager, PMO, project manager) o l'amministratore.
func canAskClarify(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (asRole bool, ok bool, err error) {
	if el.TypeKey != core.RequestType || el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return false, false, nil
	}
	has, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{"demand_manager", "pmo", "project_manager"})
	if err != nil {
		return false, false, err
	}
	if has {
		return true, true, nil
	}
	return false, engine.ActsAsAdmin(actor), nil
}

// Clarifications elenca domande e risposte di una richiesta e dice se chi guarda può chiederne un'altra.
func (s *Service) Clarifications(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ClarifyView, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != core.RequestType {
		return nil, engine.ErrNotFound
	}
	out := &ClarifyView{}
	if out.Items, err = clarifications(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if _, out.CanAsk, err = canAskClarify(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if _, out.To, err = requesters(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if out.To == nil {
		out.To = []string{}
	}
	return out, nil
}

func cleanAnswer(field, text, emptyMsg string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", engine.Required(field, "%s", emptyMsg)
	}
	if len([]rune(text)) > maxClarify {
		return "", engine.TooLong(field, maxClarify, "testo troppo lungo (massimo %d caratteri)", maxClarify)
	}
	return text, nil
}

// AskClarification: chi segue la richiesta chiede un chiarimento al richiedente. Va bene in ogni fase aperta.
func (s *Service) AskClarification(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, question string) (*Clarification, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != core.RequestType {
		return nil, engine.ErrNotFound
	}
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return nil, engine.InvalidCode("validation.report.clarify_closed", "element", "la richiesta è chiusa: non c'è più niente da chiarire")
	}
	question, err = cleanAnswer("question", question, "scrivi che cosa vuoi chiedere al richiedente")
	if err != nil {
		return nil, err
	}
	asRole, ok, err := canAskClarify(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	names, _, _, err := deciders(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if !asRole {
		// L'amministratore chiede d'ufficio: resta nella storia, con la domanda come motivazione.
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "demand.clarify_ask", ElementID: el.ID, InPlaceOf: decidersText(names), Reason: question}); err != nil {
			return nil, err
		}
	}
	to, toNames, err := requesters(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	id, err := portalsql.New(tx).AskClarification(ctx, portalsql.AskClarificationParams{ElementID: el.ID, Question: question, AskedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: to},
		referentNotice{Event: "clarify_asked", Quote: question}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "demand.clarify_ask", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, recipientsAudit{To: toNames}); err != nil {
		return nil, err
	}
	list, err := clarifications(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(c Clarification) bool { return c.ID == id })
	return &list[i], nil
}

// AnswerClarification: il richiedente risponde a un chiarimento chiesto da chi segue la richiesta.
func (s *Service) AnswerClarification(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, answer string) (*Clarification, error) {
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	q := portalsql.New(tx)
	open, err := q.OpenAsk(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		exists, e := q.AskExists(ctx, id)
		if e != nil {
			return nil, e
		}
		if exists {
			return nil, engine.InvalidCode("validation.report.clarify_answered", "id", "hai già risposto a questa domanda")
		}
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	el, err := s.Eng.Get(ctx, tx, actor, open.ElementID)
	if err != nil {
		return nil, err
	}
	answer, err = cleanAnswer("answer", answer, "scrivi la risposta: la legge chi ha fatto la domanda")
	if err != nil {
		return nil, err
	}
	mine, err := isRequester(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !mine {
		if !engine.ActsAsAdmin(actor) {
			return nil, engine.ErrForbidden
		}
		// L'amministratore risponde d'ufficio al posto del richiedente, con la risposta come motivazione.
		reqIDs, reqNames, err := requesters(ctx, tx, el.ID)
		if err != nil {
			return nil, err
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "demand.clarify_answer", ElementID: el.ID, InPlaceOf: strings.Join(reqNames, ", "), Members: reqIDs, Reason: answer}); err != nil {
			return nil, err
		}
	}
	if err := q.AnswerAsk(ctx, portalsql.AnswerAskParams{ID: id, Answer: answer, AnsweredBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if open.AskedBy != nil {
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: []string{*open.AskedBy}},
			referentNotice{Event: "clarify_answered", Quote: answer}); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "demand.clarify_answer", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	list, err := clarifications(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(c Clarification) bool { return c.ID == id })
	return &list[i], nil
}

// AnswerReturn: il richiedente risponde alla domanda per cui la richiesta è tornata in bozza, prima di reinviarla.
// La domanda (il commento del «Rimanda indietro») e la risposta restano sulla richiesta anche dopo il reinvio.
func (s *Service) AnswerReturn(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, answer string) (*Clarification, error) {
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
	if !mine && !engine.ActsAsAdmin(actor) {
		return nil, engine.ErrForbidden
	}
	answer, err = cleanAnswer("answer", answer, "scrivi la risposta: la legge chi ti ha rimandato la richiesta")
	if err != nil {
		return nil, err
	}
	note, err := lastReturn(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if note == nil || note.Kind != "back" {
		return nil, engine.InvalidCode("validation.report.return_none", "element", "la richiesta non è stata rimandata indietro: non c'è una domanda a cui rispondere")
	}
	q := portalsql.New(tx)
	asker, err := q.LastStateActor(ctx, el.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	id, err := q.AnswerReturn(ctx, portalsql.AnswerReturnParams{ElementID: el.ID, Question: note.Comment, AskedBy: asker, AskedAt: note.At,
		Answer: answer, AnsweredBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if asker != nil && *asker != actor.MemberID {
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: []string{*asker}},
			referentNotice{Event: "return_answered", Quote: answer}); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "portal.return_answer", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	list, err := clarifications(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(c Clarification) bool { return c.ID == id })
	return &list[i], nil
}
