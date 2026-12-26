package discovery

import (
	"errors"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// assistantSettings sono le scelte di chi gestisce la Discovery sull'uso dell'AI.
type assistantSettings struct {
	Reading bool    `json:"reading"`
	Limit   float64 `json:"limit"`
}

// editAssistant chiede una lettura, cambia le scelte sull'AI o decide su una proposta; handled dice se l'azione era una di queste.
func (s *Server) editAssistant(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest, result *editResult) (handled, saved bool, err error) {
	switch in.Action {
	case "read":
		saved, err = askReading(tx, e, h, in)
		result.ID = in.ID
	case "assistant":
		if !managesDiscovery(h) || in.Assistant.Reading && !in.Consent {
			return true, false, engine.ErrForbidden
		}
		if in.Assistant.Limit < 0 || in.Assistant.Limit > 10000 {
			return true, false, engine.InvalidValue("limit", "Indica una spesa fra 0 e 10.000 dollari.")
		}
		if err = dsc.SetReader(e.ctx, tx, h.ID, in.Assistant.Reading); err == nil {
			err = dsc.SetSpendLimit(e.ctx, tx, h.ID, in.Assistant.Limit)
		}
		saved = err == nil
	case "verdict_all":
		saved, err = decideAll(tx, e, h.ID, in.ID)
		result.ID = in.ID
	case "verdict":
		in.ID = in.Verdict.ID
		saved, err = decide(tx, e, h.ID, in.Verdict)
		result.ID = in.ID
	case "lookup":
		saved, err = s.askLookup(tx, e, h, in)
		result.ID = in.ID
	case "reach_link":
		saved, err = s.addReachLink(tx, e, h, in)
		result.ID = in.ID
	case "lookup_delete":
		if !engine.IsUUID(in.ID) {
			return true, false, engine.ErrNotFound
		}
		saved, err = dsc.DeleteLookup(e.ctx, tx, h.ID, in.ID)
	default:
		return false, false, nil
	}
	return true, saved, err
}

// askReading mette in coda l'ultima versione di una fonte comune, o di tutte quelle da leggere se non ne è indicata una.
// Il testo va al servizio AI: serve il consenso.
func askReading(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest) (bool, error) {
	if !in.Consent {
		return false, engine.ErrForbidden
	}
	if in.ID == "" {
		return askAllReadings(tx, e, h.ID)
	}
	if !engine.IsUUID(in.ID) {
		return false, engine.ErrNotFound
	}
	source, err := dsc.SourceForAssistant(e.ctx, tx, h.ID, in.ID)
	if err != nil {
		return false, err
	}
	if source.Private {
		return false, engine.InvalidValue("source", "Rendi comune questa nota per farla leggere: le proposte le vede tutto il gruppo.")
	}
	// Una risposta sul codice è già un punto chiaro: non c'è altro da ricavarne.
	if strings.TrimSpace(source.Body) == "" || source.Kind == "code" {
		return false, engine.InvalidValue("source", "Non c’è ancora un testo da leggere.")
	}
	in.Version = source.Version
	return dsc.AskReading(e.ctx, tx, h.ID, in.ID, source.Version)
}

// decide applica la decisione su una proposta. Accettare un punto lo aggiunge a ciò che si sa, accettare una pista
// la crea, accettare una domanda ne fa una cosa da capire. Tornare indietro toglie ciò che era stato aggiunto.
func decide(tx pgx.Tx, e *discoveryEnv, id string, v dsc.Verdict) (bool, error) {
	if !engine.IsUUID(v.ID) {
		return false, engine.ErrNotFound
	}
	if !v.Valid() {
		return false, engine.InvalidValue("verdict", "Verifica il testo e l’argomento.")
	}
	g, err := dsc.LockSuggestion(e.ctx, tx, id, v.ID)
	if err != nil {
		return false, err
	}
	if g.Rev != v.Rev || g.State == v.State || v.State != "new" && g.State != "new" {
		return false, engine.ErrConflict
	}
	if g.State == "accepted" {
		if err := undo(tx, e, id, &g); err != nil {
			return false, err
		}
	}
	if v.State == "accepted" {
		if text := strings.TrimSpace(v.Text); text != "" {
			g.Text = text
		}
		if err := accept(tx, e, id, &g, v); err != nil {
			return false, err
		}
	}
	g.State = v.State
	return dsc.RecordVerdict(e.ctx, tx, id, g)
}

func accept(tx pgx.Tx, e *discoveryEnv, id string, g *dsc.Suggestion, v dsc.Verdict) error {
	if g.Kind == "question" {
		v.NewTopic, v.TopicID = clip.Runes(g.Text, 160), ""
	}
	topic, created, err := suggestionTopic(tx, e, id, v)
	if err != nil {
		return err
	}
	g.TopicID = topic.ID
	switch g.Kind {
	case "question":
		// Una domanda che c'era già non è nata da questa proposta: tornando indietro non si tocca.
		if !created {
			g.TopicID = ""
		}
		return nil
	case "lead":
		lead := dsc.Lead{TopicID: topic.ID, Kind: g.LeadKind, Title: clip.Runes(g.Text, 240), Note: g.Why}
		ok, err := saveLead(tx, e, id, &lead)
		if err == nil && !ok {
			err = engine.ErrConflict
		}
		g.LeadID = lead.ID
		return err
	}
	topic.AddPoint(g.Text, sourceRef(*g))
	return keepTopic(tx, e, id, &topic)
}

// suggestionTopic trova l'argomento scelto, o lo crea (created); un titolo che c'è già indica quello.
func suggestionTopic(tx pgx.Tx, e *discoveryEnv, id string, v dsc.Verdict) (topic dsc.Topic, created bool, err error) {
	title := strings.TrimSpace(v.NewTopic)
	if title == "" {
		if !engine.IsUUID(v.TopicID) {
			return topic, false, engine.InvalidValue("topic", "Scegli a che cosa si riferisce.")
		}
		topic, err = dsc.FindTopic(e.ctx, tx, id, v.TopicID)
		return topic, false, err
	}
	book, err := dsc.LoadNotebook(e.ctx, tx, id)
	if err != nil {
		return topic, false, err
	}
	if i := slices.IndexFunc(book.Topics, func(t dsc.Topic) bool { return strings.EqualFold(t.Title, title) }); i >= 0 {
		return book.Topics[i], false, nil
	}
	if len(book.Topics) >= maxTopics {
		return topic, false, engine.InvalidValue("topic", "Ci sono già troppe cose da capire: scegline una.")
	}
	topic = dsc.Topic{Title: title}
	if err := keepTopic(tx, e, id, &topic); err != nil {
		return topic, false, err
	}
	topic, err = dsc.FindTopic(e.ctx, tx, id, topic.ID)
	return topic, true, err
}

func keepTopic(tx pgx.Tx, e *discoveryEnv, id string, t *dsc.Topic) error {
	ok, err := saveTopic(tx, e, id, t)
	if err == nil && !ok {
		err = engine.ErrConflict
	}
	return err
}

func sourceRef(g dsc.Suggestion) string { return dsc.SourceRef(g.SourceID, g.Version) }

// undo toglie ciò che la proposta aveva aggiunto, se nessuno l'ha più toccato. Un testo riscritto resta com'è.
func undo(tx pgx.Tx, e *discoveryEnv, id string, g *dsc.Suggestion) error {
	if g.Kind == "lead" {
		if g.LeadID == "" {
			return nil
		}
		lead := g.LeadID
		g.LeadID = ""
		_, err := dsc.DeleteLead(e.ctx, tx, id, lead, 1)
		return err
	}
	if g.TopicID == "" {
		return nil
	}
	topic, err := dsc.FindTopic(e.ctx, tx, id, g.TopicID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if g.Kind == "question" {
		g.TopicID = ""
		if topic.Rev > 1 || topic.Known != "" {
			return nil
		}
		used, err := dsc.TopicInUse(e.ctx, tx, id, topic.ID)
		if err != nil || used {
			return err
		}
		_, err = dsc.DeleteTopic(e.ctx, tx, id, topic.ID, topic.Rev)
		return err
	}
	if !topic.RemovePoint(g.Text) {
		return nil
	}
	cited, err := dsc.SourceStillCited(e.ctx, tx, id, *g)
	if err != nil {
		return err
	}
	if !cited {
		topic.Cites = slices.DeleteFunc(topic.Cites, func(c string) bool { return c == sourceRef(*g) })
	}
	return keepTopic(tx, e, id, &topic)
}

// chatStart apre una conversazione nuova con le scelte e il consenso dati una volta per tutte.
func chatStart(tx pgx.Tx, e *discoveryEnv, id string, in assistRequest) (dsc.Chat, error) {
	if !in.Consent {
		return dsc.Chat{}, engine.ErrForbidden
	}
	title := strings.Join(strings.Fields(in.Text), " ")
	c := dsc.Chat{ID: db.NewID(), Title: clip.Runes(title, 160), OwnNotes: in.OwnNotes, Company: in.Company}
	return c, dsc.StartChat(e.ctx, tx, id, c)
}
