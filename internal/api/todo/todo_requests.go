package todo

import (
	"context"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/todo"
)

// «Da fare», richieste da far avanzare: quelle il cui passo dopo spetta a chi guarda.

// stakeholderOf dice di chi sono le richieste da cercare: chi amministra riceve anche quelle affidate a un gruppo vuoto.
func stakeholderOf(ctx context.Context, tx pgx.Tx, actor engine.Actor) (todo.Stakeholder, error) {
	who := todo.Stakeholder{MemberID: actor.MemberID}
	if !shared.ActorAdmin(actor) {
		return who, nil
	}
	var err error
	who.EmptyGroups, err = todo.EmptyGroups(ctx, tx)
	return who, err
}

func (s *Server) todoRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	// Prima si cercano i ruoli dell'attore. Senza incarichi si evita la scansione delle richieste.
	who, err := stakeholderOf(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	involved, err := todo.MemberHasStakes(ctx, tx, who)
	if err != nil || !involved {
		return nil, err
	}
	phases, err := s.advancePhases(ctx, tx, who)
	if err != nil {
		return nil, err
	}
	if len(phases) == 0 {
		return nil, nil
	}
	cands, err := todo.AdvanceCandidates(ctx, tx, who, phases)
	if err != nil {
		return nil, err
	}
	visible := make(map[string]*engine.Element, len(cands))
	var ids []string
	for _, c := range cands {
		el, err := s.Engine.Get(ctx, tx, actor, c.ID)
		if err != nil {
			if forbiddenIsEmpty(err) == nil {
				continue
			}
			return nil, err
		}
		visible[c.ID] = el
		ids = append(ids, c.ID)
	}
	preview, err := s.Requirements.WithRequestPreviews(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, c := range cands {
		el := visible[c.ID]
		if el == nil {
			continue
		}
		it, ok, err := s.requestToAdvance(ctx, tx, preview, actor, who, c, el)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, it)
		}
	}
	return out, nil
}

// advancePhases elenca le fasi da far avanzare, nella forma «versione:fase»; dipendono dalla versione del processo e si leggono una volta per versione.
func (s *Server) advancePhases(ctx context.Context, tx pgx.Tx, who todo.Stakeholder) ([]string, error) {
	pairs, err := todo.RequestTypeVersions(ctx, tx, who)
	if err != nil {
		return nil, err
	}
	var phases []string
	for _, x := range pairs {
		var ver *string
		if x.Version != "" {
			ver = &x.Version
		}
		ph, err := s.Engine.AdvancePhasesOf(ctx, tx, x.Type, ver)
		if err != nil {
			return nil, err
		}
		for name := range ph {
			phases = append(phases, x.Version+":"+name)
		}
	}
	return phases, nil
}

// requestToAdvance compone la voce di una richiesta che l'attore deve far avanzare; ok è falso se la richiesta non è sua da muovere.
func (s *Server) requestToAdvance(ctx context.Context, tx pgx.Tx, preview context.Context, actor engine.Actor, who todo.Stakeholder, c todo.AdvanceCandidate, el *engine.Element) (todoItem, bool, error) {
	kind, st, err := s.Engine.NextStep(preview, tx, actor, el)
	if err != nil {
		return todoItem{}, false, err
	}
	if st == nil && len(who.EmptyGroups) > 0 {
		return s.requestNobodyMoves(ctx, tx, preview, actor, who, c, el)
	}
	if st == nil || (kind == engine.AdvanceResubmit && (c.From == "" || strings.EqualFold(c.From, el.State))) {
		return todoItem{}, false, nil
	}
	ok, err := todo.StepIsMine(ctx, tx, actor.MemberID, el, kind, st)
	if err != nil {
		return todoItem{}, false, err
	}
	if !ok {
		return todoItem{}, false, nil
	}
	it := todoItem{Kind: kind, ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, Step: stepOf(st)}
	if kind == engine.AdvanceStart {
		// Il progetto nato dalla richiesta è ancora da impostare: prima quello (todo_tasks.go).
		setup, err := todo.ProjectToSetUp(ctx, tx, el.ID)
		if err != nil {
			return todoItem{}, false, err
		}
		if setup != nil {
			it.Kind, it.Step = "project_setup", nil
			it.Context, it.ContextKey, it.ContextID = setup.Context, setup.ContextKey, setup.ContextID
		} else if prj, err := todo.ProjectOfRequest(ctx, tx, el.ID); err != nil {
			return todoItem{}, false, err
		} else if prj != nil {
			// L'esecuzione si avvia sul progetto: la richiesta avanza con lui, senza un secondo «Avvia».
			it.Kind, it.Step = "project_follow", nil
			it.Context, it.ContextKey, it.ContextID = prj.Context, prj.ContextKey, prj.ContextID
		}
	}
	if it.EstimateWaits, err = s.estimateWaits(ctx, tx, actor, el, it.Step); err != nil {
		return todoItem{}, false, err
	}
	if kind == engine.AdvanceResubmit {
		it.Note, it.By, it.Since = c.Comment, c.By, c.At
	} else {
		it.Since = c.At
	}
	return it, true, nil
}

// requestNobodyMoves compone la voce per chi amministra quando il passaggio spetta a un gruppo vuoto: lo può fare d'ufficio,
// con la motivazione, ma la cosa da sapere è che nel gruppo non c'è nessuno.
func (s *Server) requestNobodyMoves(ctx context.Context, tx pgx.Tx, preview context.Context, actor engine.Actor, who todo.Stakeholder, c todo.AdvanceCandidate, el *engine.Element) (todoItem, bool, error) {
	kind, st, err := s.Engine.NextStepForced(preview, tx, actor, el)
	if err != nil || st == nil || kind == engine.AdvanceResubmit {
		return todoItem{}, false, err
	}
	nobody, err := todo.StepUnattended(ctx, tx, who, el.ID, st)
	if err != nil || !nobody {
		return todoItem{}, false, err
	}
	return todoItem{Kind: kind, ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, Step: stepOf(st), Since: c.At, Unattended: true}, true, nil
}
