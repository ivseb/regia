package discovery

import (
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	dai "regia/internal/ai/discovery"
	"regia/internal/api/shared"
	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
)

// tidy propone un testo ordinato per un argomento, con i contrasti da decidere. Rev è la revisione letta: il
// salvataggio la confronta, così una modifica arrivata nel frattempo non si perde.
func (a *assistRun) tidy() (tidyResponse, error) {
	var in dai.TidyInput
	var out tidyResponse
	err := a.s.discoveryTx(a.e, true, func(tx pgx.Tx) error {
		if _, err := a.open(tx, true); err != nil {
			return err
		}
		if !engine.IsUUID(a.in.Item) {
			return engine.ErrNotFound
		}
		book, err := dsc.LoadNotebook(a.e.ctx, tx, a.id)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(book.Topics, func(t dsc.Topic) bool { return t.ID == a.in.Item })
		if i < 0 {
			return engine.ErrNotFound
		}
		topic := book.Topics[i]
		out.Rev = topic.Rev
		in.Topic = topicsForAI(book.Topics[i : i+1])[0]
		in.Points, err = approvedPoints(tx, a.e, a.id, topic, book.Materials)
		if err == nil && topic.Known == "" && len(in.Points) == 0 {
			err = engine.InvalidValue("topic", "Non c’è ancora un testo da riordinare.")
		}
		return err
	})
	if err != nil {
		return out, err
	}
	var failure error
	out.Tidy, failure = a.s.discoveryAI().TidyTopic(a.e.ctx, a.run, in)
	return out, a.close("tidy", len(in.Points), failure, nil)
}

// approvedPoints sono le proposte accettate su un argomento, con l'area da cui vengono.
func approvedPoints(tx pgx.Tx, e *discoveryEnv, id string, topic dsc.Topic, materials []dsc.Material) ([]dai.Point, error) {
	list, err := dsc.Suggestions(e.ctx, tx, id, "", false)
	if err != nil {
		return nil, err
	}
	areas := map[string]string{}
	for _, m := range materials {
		areas[m.SourceID] = m.Area
	}
	var out []dai.Point
	for _, g := range list {
		if g.State == "accepted" && g.TopicID == topic.ID && g.Kind != "lead" && g.Kind != "question" {
			out = append(out, dai.Point{Kind: g.Kind, Text: g.Text, Area: areas[g.SourceID], Cite: sourceRef(g)})
		}
	}
	return out, nil
}

// prepare propone le domande di un incontro da ciò che resta aperto. Se l'incontro ha un argomento si parte da quello.
func (a *assistRun) prepare() (prepareResponse, error) {
	var in dai.PrepareInput
	err := a.s.discoveryTx(a.e, true, func(tx pgx.Tx) error {
		h, err := a.open(tx, true)
		if err != nil {
			return err
		}
		if !engine.IsUUID(a.in.Item) {
			return engine.ErrNotFound
		}
		source, err := dsc.SourceForAssistant(a.e.ctx, tx, a.id, a.in.Item)
		if err != nil {
			return err
		}
		if source.Kind != "interview" {
			return engine.ErrNotFound
		}
		book, err := dsc.LoadNotebook(a.e.ctx, tx, a.id)
		if err != nil {
			return err
		}
		in = meetingInput(h, source, book)
		open, err := dsc.Suggestions(a.e.ctx, tx, a.id, "", true)
		for _, g := range open {
			if g.Kind == "question" {
				in.Open = append(in.Open, g.Text)
			}
		}
		return err
	})
	if err != nil {
		return prepareResponse{}, err
	}
	questions, failure := a.s.discoveryAI().PrepareMeeting(a.e.ctx, a.run, in)
	return prepareResponse{Questions: questions}, a.close("prepare", 1, failure, nil)
}

func meetingInput(h discoveryHead, source dsc.AssistantSource, book dsc.Notebook) dai.PrepareInput {
	in := dai.PrepareInput{Goal: h.Purpose(), Title: source.Title}
	topic := ""
	for _, m := range book.Materials {
		if m.SourceID != source.ID {
			continue
		}
		in.People, in.Area, topic = m.People, m.Area, m.TopicID
		for _, q := range m.Questions {
			in.Asked = append(in.Asked, q.Text)
		}
	}
	for _, t := range book.Topics {
		if topic == "" || topic == t.ID {
			in.Topics = append(in.Topics, topicsForAI([]dsc.Topic{t})...)
		}
	}
	for _, l := range book.Leads {
		if (topic == "" || topic == l.TopicID) && l.State != "done" && l.State != "dead" {
			in.Leads = append(in.Leads, l.Title+" "+l.Note)
		}
	}
	return in
}

// listChats elenca le conversazioni di chi chiede, dall'ultima usata.
func (s *Server) listChats(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out chatsResponse
	if s.readDiscovery(w, r, p, func(tx pgx.Tx, e *discoveryEnv, id string) (err error) {
		out.Items, err = dsc.Chats(e.ctx, tx, id)
		return err
	}) {
		shared.WriteJSON(w, http.StatusOK, out)
	}
}

// getChat legge una conversazione di chi chiede con domande e risposte.
func (s *Server) getChat(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out chatResponse
	if s.readDiscovery(w, r, p, func(tx pgx.Tx, e *discoveryEnv, id string) (err error) {
		if !engine.IsUUID(r.PathValue("chat")) {
			return engine.ErrNotFound
		}
		out.Chat, out.Exchanges, err = dsc.LoadChat(e.ctx, tx, id, r.PathValue("chat"))
		return err
	}) {
		shared.WriteJSON(w, http.StatusOK, out)
	}
}

// deleteChat elimina una conversazione di chi chiede.
func (s *Server) deleteChat(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	e, err := s.discoverySession(r, p)
	if err == nil {
		err = s.discoveryTx(e, false, func(tx pgx.Tx) error {
			id, chat := r.PathValue("id"), r.PathValue("chat")
			if !engine.IsUUID(id) || !engine.IsUUID(chat) {
				return engine.ErrNotFound
			}
			ok, err := dsc.DeleteChat(e.ctx, tx, id, chat)
			if err == nil && !ok {
				err = engine.ErrNotFound
			}
			return err
		})
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listSuggestions elenca ciò che l'assistente propone: di una fonte (parametro `source`) o tutto ciò che aspetta una decisione.
func (s *Server) listSuggestions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out suggestionsResponse
	if s.readDiscovery(w, r, p, func(tx pgx.Tx, e *discoveryEnv, id string) (err error) {
		source := r.URL.Query().Get("source")
		if source != "" && !engine.IsUUID(source) {
			return engine.ErrNotFound
		}
		out.Items, err = dsc.Suggestions(e.ctx, tx, id, source, source == "")
		return err
	}) {
		shared.WriteJSON(w, http.StatusOK, out)
	}
}

// readDiscovery verifica l’accesso e gestisce gli errori. Il chiamante invia i dati solo dopo il commit.
func (s *Server) readDiscovery(w http.ResponseWriter, r *http.Request, p *auth.Principal, fn func(pgx.Tx, *discoveryEnv, string) error) bool {
	shared.Quiet(r)
	w.Header().Set("Cache-Control", "private, no-store")
	e, err := s.discoverySession(r, p)
	if err == nil {
		err = s.discoveryTx(e, true, func(tx pgx.Tx) error {
			id := r.PathValue("id")
			if !engine.IsUUID(id) {
				return engine.ErrNotFound
			}
			if _, err := e.load(tx, id, false); err != nil {
				return err
			}
			return fn(tx, e, id)
		})
	}
	if err != nil {
		s.fail(w, r, err)
		return false
	}
	return true
}
