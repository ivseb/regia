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

// Chiarimenti tra chi segue la richiesta e il richiedente (verifica di usabilità, C11, C12 e C13).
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
	rows, err := tx.Query(ctx, `select c.id::text, c.kind, c.question, coalesce(q.display_name, ''), c.asked_at, coalesce(c.answer, ''),
		       coalesce(a.display_name, ''), c.answered_at
		from clarifications c
		left join members q on q.tenant_id = c.tenant_id and q.id = c.asked_by
		left join members a on a.tenant_id = c.tenant_id and a.id = c.answered_by
		where c.element_id = $1 order by c.asked_at, c.id`, elementID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Clarification])
	if out == nil {
		out = []Clarification{}
	}
	return out, err
}

// requesters: chi ha aperto la richiesta (segnalatore e richiedenti), per avvisarli.
func requesters(ctx context.Context, tx pgx.Tx, elementID string) (ids, names []string, err error) {
	rows, err := tx.Query(ctx, `select m.id::text, m.display_name from members m
		where m.id in (select e.reporter_id from elements e where e.id = $1 and e.reporter_id is not null
		  union select sh.member_id from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		    where sh.element_id = $1 and r.key = 'requester' and sh.member_id is not null)
		  and m.status = 'active' order by m.display_name`, elementID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, nil, err
		}
		ids, names = append(ids, id), append(names, name)
	}
	return ids, names, rows.Err()
}

// canAskClarify: chi segue la richiesta (demand manager, PMO, project manager) o l'amministratore.
func canAskClarify(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (asRole bool, ok bool, err error) {
	if el.TypeKey != requestType || el.StateCategory == "done" || el.StateCategory == "cancelled" {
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
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != requestType {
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
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != requestType {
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
	var id string
	if err := tx.QueryRow(ctx, `insert into clarifications (tenant_id, element_id, kind, question, asked_by) values (app_tenant(), $1, 'ask', $2, $3::uuid) returning id::text`,
		el.ID, question, nullIfEmpty(actor.MemberID)).Scan(&id); err != nil {
		return nil, err
	}
	if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: to,
		Payload: map[string]any{"event": "clarify_asked", "quote": question}}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "demand.clarify_ask", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"to": toNames}}); err != nil {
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
	var elementID string
	var askedBy *string
	err := tx.QueryRow(ctx, `select element_id::text, asked_by::text from clarifications where id = $1 and kind = 'ask' and answered_at is null for update`, id).Scan(&elementID, &askedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if e := tx.QueryRow(ctx, `select exists (select 1 from clarifications where id = $1 and kind = 'ask')`, id).Scan(&exists); e != nil {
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
	el, err := s.eng.Get(ctx, tx, actor, elementID)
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
	if _, err := tx.Exec(ctx, `update clarifications set answer = $2, answered_by = $3::uuid, answered_at = now() where id = $1`, id, answer, nullIfEmpty(actor.MemberID)); err != nil {
		return nil, err
	}
	if askedBy != nil {
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: []string{*askedBy},
			Payload: map[string]any{"event": "clarify_answered", "quote": answer}}); err != nil {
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
	var asker *string
	if err := tx.QueryRow(ctx, `select a.actor_id::text from activities a where a.element_id = $1 and a.kind = 'state' order by a.created_at desc, a.id desc limit 1`, el.ID).Scan(&asker); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var id string
	err = tx.QueryRow(ctx, `insert into clarifications (tenant_id, element_id, kind, question, asked_by, asked_at, answer, answered_by, answered_at)
		values (app_tenant(), $1, 'return', $2, $3::uuid, $4, $5, $6::uuid, now())
		on conflict (tenant_id, element_id, asked_at) where kind = 'return' do update set answer = excluded.answer, answered_by = excluded.answered_by, answered_at = excluded.answered_at
		returning id::text`, el.ID, note.Comment, asker, note.At, answer, nullIfEmpty(actor.MemberID)).Scan(&id)
	if err != nil {
		return nil, err
	}
	if asker != nil && *asker != actor.MemberID {
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: []string{*asker},
			Payload: map[string]any{"event": "return_answered", "quote": answer}}); err != nil {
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
