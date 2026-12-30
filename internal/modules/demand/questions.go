package demand

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Le domande aperte di una richiesta: le cose da decidere, ciascuna con chi risponde. Restano fra «che cosa manca» finché
// qualcuno risponde e non fermano nessun passaggio, a meno che il processo lo chieda (fatto open_questions).

const (
	maxQuestion  = 600
	maxWho       = 200
	maxAnswer    = 2000
	maxQuestions = 60
	// FactOpenQuestions è il numero di domande senza risposta, per le condizioni dei processi.
	FactOpenQuestions = "open_questions"
)

// NewQuestion è una domanda da aggiungere. MemberID è chi risponde quando è una persona dell'organizzazione, Who quando si
// dice a parole.
type NewQuestion struct {
	Question string `json:"question"`
	Who      string `json:"who"`
	MemberID string `json:"member_id"`
}

// Question è una domanda come la vede chi apre la richiesta.
type Question struct {
	ID         string     `json:"id"`
	Question   string     `json:"question"`
	Who        string     `json:"who,omitempty"`
	MemberID   string     `json:"member_id,omitempty"`
	AskedAt    time.Time  `json:"asked_at"`
	Answer     string     `json:"answer,omitempty"`
	AnsweredBy string     `json:"answered_by,omitempty"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
	// Mine: tocca a chi guarda; CanAnswer: può rispondere, perché tocca a lui o perché può modificare la richiesta.
	Mine      bool `json:"mine,omitempty"`
	CanAnswer bool `json:"can_answer,omitempty"`
}

// Questions sono le domande di una richiesta; CanEdit dice se chi guarda può aggiungerle, affidarle e toglierle.
type Questions struct {
	Items   []Question `json:"items"`
	CanEdit bool       `json:"can_edit"`
}

// Open conta le domande senza risposta.
func (q Questions) Open() (n int) {
	for _, x := range q.Items {
		if x.AnsweredAt == nil {
			n++
		}
	}
	return n
}

// questionNotice è l'avviso di una domanda affidata, o della risposta che è arrivata.
type questionNotice struct {
	Event string `json:"event"`
	Quote string `json:"quote"`
}

// mayEditContent dice se chi agisce può cambiare la richiesta adesso: ne ha il diritto e la richiesta non è ferma.
func (s *Service) mayEditContent(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	ok, err := s.mayEditData(ctx, tx, actor, el)
	if err != nil || !ok {
		return false, err
	}
	return el.StateCategory != "done" && el.StateCategory != "cancelled", nil
}

// QuestionsOf elenca le domande della richiesta, prima quelle aperte.
func (s *Service) QuestionsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (Questions, error) {
	out := Questions{Items: []Question{}}
	rows, err := requestsql.New(tx).QuestionsOf(ctx, el.ID)
	if err != nil {
		return out, err
	}
	if out.CanEdit, err = s.mayEditContent(ctx, tx, actor, el); err != nil {
		return out, err
	}
	for _, r := range rows {
		q := Question{ID: r.ID, Question: r.Question, Who: r.Who, MemberID: sqlval.Deref(r.MemberID), AskedAt: r.AskedAt.Time,
			Answer: sqlval.Deref(r.Answer), AnsweredBy: sqlval.Deref(r.AnsweredName)}
		if r.AnsweredAt.Valid {
			q.AnsweredAt = &r.AnsweredAt.Time
		}
		if r.MemberName != nil {
			q.Who = *r.MemberName
		}
		q.Mine = q.MemberID != "" && q.MemberID == actor.MemberID
		q.CanAnswer = out.CanEdit || q.Mine && el.StateCategory != "done" && el.StateCategory != "cancelled"
		out.Items = append(out.Items, q)
	}
	return out, nil
}

// AddQuestions aggiunge le domande che la richiesta non ha già; chi chiama ha già controllato il diritto di scriverci. Un
// nome che è di una sola persona dell'organizzazione diventa quella persona, che riceve l'avviso.
func (s *Service) AddQuestions(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in []NewQuestion) error {
	if len(in) == 0 {
		return nil
	}
	q := requestsql.New(tx)
	rows, err := q.QuestionsOf(ctx, el.ID)
	if err != nil {
		return err
	}
	known := make([]string, len(rows))
	for i, r := range rows {
		known[i] = strings.ToLower(r.Question)
	}
	for _, n := range in {
		if n, err = cleanQuestion(n); err != nil {
			return err
		}
		if slices.Contains(known, strings.ToLower(n.Question)) {
			continue
		}
		if len(known) >= maxQuestions {
			return engine.InvalidCode("validation.demand.questions_many", "question", "ci sono già troppe domande: rispondi o togline qualcuna")
		}
		known = append(known, strings.ToLower(n.Question))
		if n.MemberID == "" && n.Who != "" {
			if named, err := q.MembersNamed(ctx, n.Who); err != nil {
				return err
			} else if len(named) == 1 {
				n.MemberID = named[0]
			}
		}
		if err := q.AddQuestion(ctx, requestsql.AddQuestionParams{ID: db.NewID(), ElementID: el.ID, Question: n.Question, Who: n.Who,
			MemberID: sqlval.OptionalString(n.MemberID), AskedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return questionError(err)
		}
		if err := tellQuestion(ctx, tx, actor, el, n.MemberID, "question_asked", n.Question); err != nil {
			return err
		}
	}
	return nil
}

func cleanQuestion(n NewQuestion) (NewQuestion, error) {
	n.Question, n.Who = strings.TrimSpace(n.Question), strings.TrimSpace(n.Who)
	switch {
	case n.Question == "":
		return n, engine.Required("question", "scrivi la domanda")
	case utf8.RuneCountInString(n.Question) > maxQuestion:
		return n, engine.TooLong("question", maxQuestion, "la domanda è troppo lunga (massimo %d caratteri)", maxQuestion)
	case utf8.RuneCountInString(n.Who) > maxWho:
		return n, engine.TooLong("who", maxWho, "il nome è troppo lungo (massimo %d caratteri)", maxWho)
	case n.MemberID != "" && !engine.IsUUID(n.MemberID):
		return n, engine.ErrNotFound
	}
	return n, nil
}

func questionError(err error) error {
	if strings.Contains(err.Error(), "foreign key") {
		return engine.ErrNotFound
	}
	return err
}

// tellQuestion avvisa la persona, se c'è e non è chi sta agendo.
func tellQuestion(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, member, event, quote string) error {
	if member == "" || member == actor.MemberID {
		return nil
	}
	_, err := notify.EmitReferent(ctx, tx, el.ID, actor.MemberID, member, questionNotice{Event: event, Quote: quote})
	return err
}

// AskQuestion aggiunge una domanda alla richiesta.
func (s *Service) AskQuestion(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in NewQuestion) error {
	el, err := s.requestToEdit(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	if err := s.AddQuestions(ctx, tx, actor, el, []NewQuestion{in}); err != nil {
		return err
	}
	return auditQuestion(ctx, tx, actor, el, "demand.question_ask")
}

// requestToEdit legge la richiesta e controlla che chi agisce possa cambiarla.
func (s *Service) requestToEdit(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeKey {
		return nil, engine.ErrNotFound
	}
	if ok, err := s.mayEditContent(ctx, tx, actor, el); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	return el, nil
}

func auditQuestion(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, action string) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// question legge una domanda e la richiesta a cui appartiene, che chi agisce deve poter vedere.
func (s *Service) question(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (requestsql.QuestionOwnerRow, *engine.Element, error) {
	if !engine.IsUUID(id) {
		return requestsql.QuestionOwnerRow{}, nil, engine.ErrNotFound
	}
	row, err := requestsql.New(tx).QuestionOwner(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, nil, engine.ErrNotFound
	}
	if err != nil {
		return row, nil, err
	}
	el, err := s.eng.Get(ctx, tx, actor, row.ElementID)
	return row, el, err
}

// ChangeQuestion corregge una domanda o la affida a un altro.
func (s *Service) ChangeQuestion(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NewQuestion) error {
	row, el, err := s.question(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if _, err = s.requestToEdit(ctx, tx, actor, el.ID); err != nil {
		return err
	}
	if in, err = cleanQuestion(in); err != nil {
		return err
	}
	if err := requestsql.New(tx).AssignQuestion(ctx, requestsql.AssignQuestionParams{ID: id, Question: in.Question, Who: in.Who, MemberID: sqlval.OptionalString(in.MemberID)}); err != nil {
		return questionError(err)
	}
	if in.MemberID != sqlval.Deref(row.MemberID) {
		if err := tellQuestion(ctx, tx, actor, el, in.MemberID, "question_asked", in.Question); err != nil {
			return err
		}
	}
	return auditQuestion(ctx, tx, actor, el, "demand.question_change")
}

// AnswerQuestion scrive la risposta; vuota riapre la domanda. Risponde chi la domanda riguarda, o chi può modificare la
// richiesta.
func (s *Service) AnswerQuestion(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, answer string) error {
	row, el, err := s.question(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	open := el.StateCategory != "done" && el.StateCategory != "cancelled"
	if mine := row.MemberID != nil && *row.MemberID == actor.MemberID; !mine || !open {
		if _, err := s.requestToEdit(ctx, tx, actor, el.ID); err != nil {
			return err
		}
	}
	answer = strings.TrimSpace(answer)
	if utf8.RuneCountInString(answer) > maxAnswer {
		return engine.TooLong("answer", maxAnswer, "la risposta è troppo lunga (massimo %d caratteri)", maxAnswer)
	}
	if err := requestsql.New(tx).AnswerQuestion(ctx, requestsql.AnswerQuestionParams{ID: id, Answer: sqlval.OptionalString(answer), AnsweredBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	if answer != "" {
		if err := tellQuestion(ctx, tx, actor, el, sqlval.Deref(row.AskedBy), "question_answered", answer); err != nil {
			return err
		}
	}
	return auditQuestion(ctx, tx, actor, el, "demand.question_answer")
}

// DropQuestion toglie una domanda che non serve più.
func (s *Service) DropQuestion(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	_, el, err := s.question(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if _, err = s.requestToEdit(ctx, tx, actor, el.ID); err != nil {
		return err
	}
	if err := requestsql.New(tx).DropQuestion(ctx, id); err != nil {
		return err
	}
	return auditQuestion(ctx, tx, actor, el, "demand.question_drop")
}

// QuestionWork è una richiesta con le domande affidate a chi guarda e ancora senza risposta, dalla più vecchia.
type QuestionWork struct {
	Element   *engine.Element
	Questions []AskedQuestion
}

// AskedQuestion è una domanda che aspetta una risposta, con chi l'ha fatta.
type AskedQuestion struct {
	ID       string
	Question string
	By       string
	At       time.Time
}

// QuestionsToAnswer elenca le domande che aspettano chi guarda, raccolte per richiesta.
func (s *Service) QuestionsToAnswer(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]QuestionWork, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := requestsql.New(tx).QuestionsToAnswer(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	var ids []string
	asked := map[string][]AskedQuestion{}
	for _, r := range rows {
		if asked[r.ElementID] == nil {
			ids = append(ids, r.ElementID)
		}
		asked[r.ElementID] = append(asked[r.ElementID], AskedQuestion{ID: r.ID, Question: r.Question, By: sqlval.Deref(r.AskedName), At: r.AskedAt.Time})
	}
	var out []QuestionWork
	for _, id := range ids {
		el, err := s.eng.Get(ctx, tx, actor, id)
		if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if el.StateCategory != "done" && el.StateCategory != "cancelled" {
			out = append(out, QuestionWork{Element: el, Questions: asked[id]})
		}
	}
	return out, nil
}
