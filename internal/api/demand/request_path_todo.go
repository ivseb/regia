package demand

import (
	"context"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
)

// pathTodo compone le voci «Da fare» del percorso: progetto annullato, voci calcolate dallo stato della richiesta e, se
// il progetto porta avanti la richiesta, senza l'attesa dei team; le voci che aspettano solo il progetto sostituiscono quelle da sbloccare.
func (s *Server) pathTodo(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *pathOut, def *engine.Workflow, states []engine.State, cur engine.State, facts engine.Facts, avail []engine.TransitionView) error {
	// Progetto annullato: la richiesta è ferma fuori percorso e aspetta la scelta di chi governa la domanda (la
	// stessa voce di «Da fare», todo_canceled_project.go). I passaggi da lì non sono «in avanti»: senza questa
	// riga la pagina direbbe che non c'è niente da fare.
	if cur.OffPath && !out.Closed {
		if c, perr := engine.ParseCondition(projects.FactOpenProjects + ": <1 " + projects.FactCancelledProjects + ": >0"); perr == nil && facts != nil && c.Eval(facts) {
			if len(avail) > 0 {
				out.Todo = append(out.Todo, pcTodo{Kind: "project_cancelled", Mine: true, Key: el.Key})
			} else {
				out.Todo = append(out.Todo, pcTodo{Kind: "project_cancelled_wait", Key: el.Key})
			}
		}
	}
	if t, err := s.questionsTodo(ctx, tx, actor, el); err != nil {
		return err
	} else if t != nil && !out.Closed {
		out.Todo = append(out.Todo, *t)
	}
	if t, err := s.estimateTodo(ctx, tx, actor, el, avail); err != nil {
		return err
	} else if t != nil && !out.Closed {
		out.Todo = append(out.Todo, *t)
	}
	for _, t := range buildTodo(el.Key, el.TypeKey, out) {
		if t.Kind == "nothing" && len(out.Todo) > 0 {
			continue
		}
		if t.Kind == "unblock" {
			t.Missing = missingGates(avail, t.Detail)
		}
		out.Todo = append(out.Todo, t)
	}
	// Quando è il progetto a portare avanti la richiesta, le aree toccate le stimano i team nel progetto (sono i
	// suoi work package): la richiesta non aspetta i team, e non ha un piano suo da aprire.
	if s.ProjectLed(ctx, tx, el) {
		out.Todo = slices.DeleteFunc(out.Todo, func(t pcTodo) bool { return t.Kind == "wait_team" })
	}
	// Il passaggio in avanti aspetta solo il progetto nato dalla richiesta: non c'è niente da sbloccare qui.
	if wp, err := s.waitsProject(ctx, tx, el, def, states, cur); err != nil {
		return err
	} else if wp != nil {
		out.Todo = slices.DeleteFunc(out.Todo, func(t pcTodo) bool { return t.Kind == "unblock" || t.Kind == "nothing" })
		out.Todo = append(out.Todo, *wp)
	}
	return nil
}

// questionsTodo: le domande aperte affidate a chi guarda; con una sola si legge già il testo. Quelle degli altri stanno in
// «che cosa manca», e non fermano la richiesta.
func (s *Server) questionsTodo(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*pcTodo, error) {
	if el.TypeKey != demand.TypeKey {
		return nil, nil
	}
	list, err := s.Demand.QuestionsOf(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	t := pcTodo{Kind: "answer_questions", Mine: true, Key: el.Key, Tab: "summary"}
	for _, q := range list.Items {
		if q.Mine && q.AnsweredAt == nil {
			t.Count++
			t.Detail = q.Question
		}
	}
	if t.Count == 0 {
		return nil, nil
	}
	return &t, nil
}

// estimateTodo: la stima si verifica prima di scriverci sopra il budget. A chi la verifica lo si dice sempre; a chi manda
// avanti la richiesta quando il passo dopo aspetta il budget, con chi lo deve fare o con il ruolo da assegnare. Se chi la
// verifica ne propone un'altra, tocca a chi segue la richiesta decidere.
func (s *Server) estimateTodo(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, avail []engine.TransitionView) (*pcTodo, error) {
	if el.TypeKey != demand.TypeKey {
		return nil, nil
	}
	c, err := s.Demand.EstimateCheckOf(ctx, tx, actor, el)
	if err != nil || !c.Waiting() {
		return nil, err
	}
	if p := c.Proposal; p != nil {
		if p.Mine {
			return &pcTodo{Kind: "decide_estimate", Mine: true, Key: el.Key, Tab: "summary", Who: p.By}, nil
		}
		if p.Who != "" && (p.Own || waitsBudget(avail)) {
			return &pcTodo{Kind: "wait_estimate_decision", Key: el.Key, Who: p.Who}, nil
		}
		return nil, nil
	}
	if c.Mine {
		return &pcTodo{Kind: "verify_estimate", Mine: true, Key: el.Key, Tab: "summary"}, nil
	}
	if !waitsBudget(avail) {
		return nil, nil
	}
	if c.Who != "" {
		return &pcTodo{Kind: "wait_estimate", Key: el.Key, Who: c.Who}, nil
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapVerifiesEstimate)
	if err != nil || len(roles) == 0 {
		return nil, err
	}
	return &pcTodo{Kind: "name_estimator", Mine: true, Key: el.Key, Tab: "summary", Role: roles[0]}, nil
}

// missingGates sono i nomi dei controlli non superati del passaggio verso una fase; senza nomi, i motivi per esteso.
func missingGates(avail []engine.TransitionView, to string) []string {
	for _, t := range avail {
		if t.To != to {
			continue
		}
		names := []string{}
		for _, g := range t.Gates {
			if !g.Passed && g.Name != "" {
				names = append(names, g.Name)
			}
		}
		if len(names) > 0 {
			return names
		}
		return t.Blocked
	}
	return nil
}

// waitsBudget: un passaggio in avanti di chi guarda è fermo perché manca il budget.
func waitsBudget(avail []engine.TransitionView) bool {
	return slices.ContainsFunc(avail, func(t engine.TransitionView) bool {
		return t.Forward && slices.ContainsFunc(t.Gates, func(g engine.GateResult) bool {
			return !g.Passed && g.Remedy != nil && g.Remedy.Kind == "budget"
		})
	})
}

// pathDelivery aggiunge il lavoro (richiesta → impatti → epic → story, la stessa funzione della scheda «Piano») e, se chi guarda può creare epic, la voce da fare.
func (s *Server) pathDelivery(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *pathOut) {
	if dv, err := s.Work.DeliveryOf(ctx, tx, actor, el.ID); err == nil && dv != nil {
		if len(dv.Epics) > 0 || dv.CanCreateEpic {
			out.Delivery = &pcDelivery{Epics: dv.Epics, Progress: dv.Progress}
		}
		if dv.CanCreateEpic {
			out.Todo = append(out.Todo, pcTodo{Kind: "create_epic", Mine: true, Key: el.Key, Tab: "plan"})
		}
	}
}

// waitsProject: se ogni passaggio in avanti dalla fase attuale ha un cancello non superato che dipende dal progetto
// della richiesta (rimedio «project»: che sia partito, o che sia chiuso), la voce dice che si aspetta lui.
func (s *Server) waitsProject(ctx context.Context, tx pgx.Tx, el *engine.Element, def *engine.Workflow, states []engine.State, cur engine.State) (*pcTodo, error) {
	if def == nil {
		return nil, nil
	}
	found := false
	var facts engine.Facts
	var err error
	for _, tr := range def.Transitions {
		if tr.System || !startsFromState(tr, cur) || !forwardTo(states, cur, tr.To) {
			continue
		}
		waits := false
		for _, k := range tr.Gates {
			i := slices.IndexFunc(def.Gates, func(g engine.Gate) bool { return g.Key == k })
			if i < 0 {
				continue
			}
			if r := engine.GateRemedy(def.Gates[i]); r != nil && r.Kind == "project" {
				if facts == nil {
					if facts, err = s.Engine.ElementFacts(ctx, tx, el); err != nil {
						return nil, err
					}
				}
				if c, perr := engine.ParseCondition(def.Gates[i].Condition); perr == nil && !c.Eval(facts) {
					waits = true
				}
			}
		}
		if !waits {
			return nil, nil
		}
		found = true
	}
	if !found {
		return nil, nil
	}
	first, err := s.openProjectOf(ctx, tx, el.ID)
	if err != nil || first == nil {
		return nil, err
	}
	return &pcTodo{Kind: "wait_project", Key: first.Key, Detail: first.State, Link: "/e/" + first.Key}, nil
}

// openProjectOf: il primo progetto nato dalla richiesta che non è né chiuso né annullato (nil se non c'è): è lui
// che la richiesta aspetta.
func (s *Server) openProjectOf(ctx context.Context, tx pgx.Tx, requestID string) (*engine.Element, error) {
	ids, err := projects.ProjectIDsOfRequest(ctx, tx, requestID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		p, err := s.Engine.Get(ctx, tx, engine.SystemReader, id)
		if err != nil {
			continue // progetto non leggibile: resta la voce di prima
		}
		_, cat, err := s.Engine.MeaningOfElement(ctx, tx, id)
		if err != nil || cat == "done" || cat == "cancelled" {
			continue // chiuso o annullato: non è lui che si aspetta
		}
		return p, nil
	}
	return nil, nil
}

// waitingTodos elenca ciò che si aspetta e non è di chi guarda: approvazioni, valutazioni e, per una richiesta, i team degli impatti. Chi può sollecitare o ritirare
// l'approvazione non è solo in attesa: la cosa è sua, e porta alla scheda Approvazioni.
func waitingTodos(key, typ string, o *pathOut) []pcTodo {
	out := []pcTodo{}
	for _, a := range o.Approvals {
		switch {
		case a.CanDecide:
		case a.CanNudge:
			out = append(out, pcTodo{Kind: "nudge_approval", Mine: true, Key: key, Detail: a.Stage, Who: strings.Join(a.Waiting, ", "), Tab: "approvals"})
		default:
			out = append(out, pcTodo{Kind: "wait_approval", Key: key, Detail: a.Stage, Who: strings.Join(a.Waiting, ", "), Tab: "approvals"})
		}
	}
	open, teams := 0, []string{}
	for _, rv := range o.Reviews {
		if rv.Open && !rv.Mine {
			open++
			if rv.Team != "" && !slices.Contains(teams, rv.Team) {
				teams = append(teams, rv.Team)
			}
		}
	}
	if open > 0 {
		out = append(out, pcTodo{Kind: "wait_review", Key: key, Count: open, Who: strings.Join(teams, ", "), Tab: "assessments"})
	}
	if typ == "business_request" {
		pend, tm := 0, []string{}
		for _, im := range o.Impacts {
			if im.StateCategory != "done" && im.StateCategory != "cancelled" {
				pend++
				if im.Team != "" && !slices.Contains(tm, im.Team) {
					tm = append(tm, im.Team)
				}
			}
		}
		if pend > 0 {
			out = append(out, pcTodo{Kind: "wait_team", Key: key, Count: pend, Who: strings.Join(tm, ", "), Tab: "plan"})
		}
	}
	return out
}

// buildTodo: cosa tocca a chi guarda, e se non tocca a lui, chi si aspetta. Prima ciò che è suo.
func buildTodo(key, typ string, o *pathOut) []pcTodo {
	out := []pcTodo{}
	for _, a := range o.Approvals {
		if a.CanDecide {
			out = append(out, pcTodo{Kind: "decide", Mine: true, Key: key, Detail: a.Stage, Tab: "approvals"})
		}
	}
	for _, rv := range o.Reviews {
		if !rv.Open || !rv.Mine {
			continue
		}
		kind := "exam_review"
		if rv.Stage == "compile" || rv.Stage == "clarification" {
			kind = "compile_review"
		}
		out = append(out, pcTodo{Kind: kind, Mine: true, Key: rv.Key, Detail: rv.Type, Who: rv.Team, Link: "/assessments/" + rv.Key})
	}
	for _, n := range o.Next {
		if !n.Forward || !n.Mine {
			continue
		}
		if len(n.Blocked) == 0 {
			out = append(out, pcTodo{Kind: "advance", Mine: true, Key: key, Detail: n.To, Tab: "activity"})
		} else {
			out = append(out, pcTodo{Kind: "unblock", Mine: true, Key: key, Detail: n.To, Tab: "activity"})
		}
		break
	}
	out = append(out, waitingTodos(key, typ, o)...)
	if o.Delivery != nil && o.Delivery.Progress != nil && o.Delivery.Progress.Total > 0 && o.Delivery.Progress.Done < o.Delivery.Progress.Total {
		out = append(out, pcTodo{Kind: "wait_work", Key: key, Count: o.Delivery.Progress.Total - o.Delivery.Progress.Done, Tab: "plan"})
	}
	if len(out) == 0 {
		out = append(out, pcTodo{Kind: "nothing", Key: key})
	}
	return out
}
