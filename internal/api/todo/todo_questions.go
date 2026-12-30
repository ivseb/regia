package todo

import (
	"context"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/todo"
)

// «Da fare», domande aperte delle richieste: una voce per richiesta, con tutte le domande a cui deve rispondere chi guarda.
func (s *Server) todoQuestions(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	list, err := s.Demand.QuestionsToAnswer(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	out := make([]todoItem, 0, len(list))
	for _, w := range list {
		it := todoItem{Kind: "question_answer", ID: w.Element.ID, Key: w.Element.Key, Title: w.Element.Title, State: w.Element.State, Since: &w.Questions[0].At}
		for _, q := range w.Questions {
			it.Questions = append(it.Questions, todo.AskedQuestion{Question: q.Question, By: q.By})
		}
		out = append(out, it)
	}
	return out, nil
}
