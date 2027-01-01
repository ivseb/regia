package discovery

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
)

// notebookRequest porta la voce del quaderno da salvare: ogni azione ne usa una sola.
type notebookRequest struct {
	Topic    dsc.Topic    `json:"topic"`
	Lead     dsc.Lead     `json:"lead"`
	Material dsc.Material `json:"material"`
	Decision dsc.Decision `json:"decision"`
	Need     dsc.Need     `json:"need"`
	Order    []string     `json:"order"`
}

const maxTopics = 100

// entryActions sono le azioni che confrontano la revisione della singola voce: due persone possono
// scrivere insieme cose diverse, quindi la revisione dell'intera Discovery non le ferma.
var entryActions = []string{"source", "note", "topic", "topic_delete", "topic_order", "lead", "lead_delete", "material", "source_delete", "source_visibility",
	"decision", "decision_delete", "need", "need_delete", "read", "assistant", "verdict", "verdict_all", "lookup", "lookup_delete", "reach_link",
	"picture", "picture_mark", "picture_decide", "picture_ask", "picture_use", "talk", "talk_drop", "intent",
	"document", "document_part", "document_app", "document_drop", "document_restore", "document_request"}

// editNotebook salva o elimina una voce del quaderno; handled dice se l'azione era una di queste.
func (s *Server) editNotebook(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest, result *editResult) (handled bool, err error) {
	var saved bool
	n := &in.Notebook
	switch in.Action {
	case "topic":
		saved, err = saveTopic(tx, e, h.ID, &n.Topic)
		result.ID, in.ID, in.Version = n.Topic.ID, n.Topic.ID, n.Topic.Rev
	case "topic_delete":
		if !engine.IsUUID(n.Topic.ID) {
			return true, engine.ErrNotFound
		}
		in.ID = n.Topic.ID
		saved, err = dsc.DeleteTopic(e.ctx, tx, h.ID, n.Topic.ID, n.Topic.Rev)
	case "topic_order":
		if len(n.Order) > maxTopics || slices.ContainsFunc(n.Order, func(id string) bool { return !engine.IsUUID(id) }) {
			return true, engine.ErrNotFound
		}
		saved, err = dsc.OrderTopics(e.ctx, tx, h.ID, n.Order)
	case "lead":
		saved, err = saveLead(tx, e, h.ID, &n.Lead)
		result.ID, in.ID, in.Version = n.Lead.ID, n.Lead.ID, n.Lead.Rev
	case "lead_delete":
		if !engine.IsUUID(n.Lead.ID) {
			return true, engine.ErrNotFound
		}
		in.ID = n.Lead.ID
		saved, err = dsc.DeleteLead(e.ctx, tx, h.ID, n.Lead.ID, n.Lead.Rev)
	case "material":
		in.ID, in.Version = n.Material.SourceID, n.Material.Rev
		result.ID = n.Material.SourceID
		saved, err = saveMaterial(tx, e, h, n.Material)
	case "source_delete", "source_visibility":
		result.ID = in.ID
		saved, err = changeSource(tx, e, h, in)
	default:
		if handled, saved, err = editDocument(tx, e, h, in, result); !handled {
			if handled, saved, err = s.editAssistant(tx, e, h, in, result); !handled {
				if handled, saved, err = s.editPicture(tx, e, h, in, result); !handled {
					if handled, saved, err = s.editRequestDocument(tx, e, h, in, result); !handled {
						return false, nil
					}
				}
			}
		}
	}
	if err == nil && !saved {
		err = engine.ErrConflict
	}
	return true, err
}

func saveTopic(tx pgx.Tx, e *discoveryEnv, id string, t *dsc.Topic) (bool, error) {
	t.Title, t.Known = strings.TrimSpace(t.Title), strings.TrimSpace(t.Known)
	if t.State == "" {
		t.State = "open"
	}
	if !t.Valid() {
		return false, engine.InvalidValue("topic", "Indica che cosa volete capire.")
	}
	if err := entryIdentity(&t.ID, t.Rev); err != nil {
		return false, err
	}
	var err error
	if t.Cites, err = dsc.SharedCites(e.ctx, tx, id, t.Cites); err != nil {
		return false, err
	}
	return dsc.SaveTopic(e.ctx, tx, id, *t)
}

func saveLead(tx pgx.Tx, e *discoveryEnv, id string, l *dsc.Lead) (bool, error) {
	l.Title, l.Note, l.SuggestedBy = strings.TrimSpace(l.Title), strings.TrimSpace(l.Note), strings.TrimSpace(l.SuggestedBy)
	if l.State == "" {
		l.State = "todo"
		if l.Kind == "idea" {
			l.State = "unconfirmed"
		}
	}
	if !l.Valid() {
		return false, engine.InvalidValue("lead", "Indica da chi o da dove partire.")
	}
	if err := entryIdentity(&l.ID, l.Rev); err != nil {
		return false, err
	}
	if err := checkTopic(tx, e, id, l.TopicID); err != nil {
		return false, err
	}
	if l.ParentID != "" {
		if !engine.IsUUID(l.ParentID) {
			return false, engine.ErrNotFound
		}
		// Una pista nasce sotto un'altra dello stesso argomento, altrimenti l'albero non si legge.
		topic, err := dsc.LeadTopic(e.ctx, tx, id, l.ParentID)
		if err != nil {
			return false, err
		}
		if topic != l.TopicID && l.Rev == 0 {
			return false, engine.ErrNotFound
		}
	}
	return dsc.SaveLead(e.ctx, tx, id, *l)
}

func checkTopic(tx pgx.Tx, e *discoveryEnv, id, topic string) error {
	if !engine.IsUUID(topic) {
		return engine.ErrNotFound
	}
	ok, err := dsc.TopicExists(e.ctx, tx, id, topic)
	if err == nil && !ok {
		err = engine.ErrNotFound
	}
	return err
}

func saveMaterial(tx pgx.Tx, e *discoveryEnv, h discoveryHead, m dsc.Material) (bool, error) {
	if !engine.IsUUID(m.SourceID) {
		return false, engine.ErrNotFound
	}
	if !m.Valid() {
		return false, engine.InvalidValue("material", "Verifica persone e domande.")
	}
	if m.TopicID != "" {
		if err := checkTopic(tx, e, h.ID, m.TopicID); err != nil {
			return false, err
		}
	}
	if err := writableSource(tx, e, h, m.SourceID, false); err != nil {
		return false, err
	}
	return dsc.SaveMaterial(e.ctx, tx, h.ID, m)
}

// changeSource elimina una fonte o cambia chi la vede: lo fa solo chi l'ha scritta, o chi amministra.
// Renderla comune è una condivisione, quindi chiede lo stesso consenso di una fonte nuova.
func changeSource(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest) (bool, error) {
	if !engine.IsUUID(in.ID) {
		return false, engine.ErrNotFound
	}
	if e.admin {
		if err := writableSource(tx, e, h, in.ID, true); err != nil {
			return false, err
		}
	}
	if in.Action == "source_delete" {
		return dsc.DeleteSource(e.ctx, tx, h.ID, in.ID, in.Version, e.admin)
	}
	if !in.Private && !in.Consent {
		return false, engine.ErrForbidden
	}
	if err := notFromCode(tx, e, h.ID, in.ID); err != nil {
		return false, err
	}
	return dsc.SetSourcePrivate(e.ctx, tx, h.ID, in.ID, in.Version, in.Private, e.admin)
}

// notFromCode nega di riscrivere o nascondere una risposta trovata nel codice: è di tutto il gruppo e porta le sue prove.
func notFromCode(tx pgx.Tx, e *discoveryEnv, id, source string) error {
	src, err := dsc.SourceForAssistant(e.ctx, tx, id, source)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // lo dirà il salvataggio, come per ogni fonte che non si vede
	}
	if err == nil && src.Kind == "code" {
		err = engine.InvalidValue("source", "Una risposta trovata nel codice non si riscrive: si può eliminare e rifare la domanda.")
	}
	return err
}

// describeSource salva insieme alla fonte nuova i suoi dati (argomento, quando, con chi, domande), se ci sono.
func describeSource(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest) error {
	m := in.Notebook.Material
	if m.TopicID == "" && m.HeldAt == nil && m.People == "" && m.Area == "" && len(m.Questions) == 0 {
		return nil
	}
	m.SourceID, m.Rev = in.ID, 0
	_, err := saveMaterial(tx, e, h, m)
	return err
}

// writableSource richiede il motivo se chi amministra supera i diritti sulla singola fonte.
func writableSource(tx pgx.Tx, e *discoveryEnv, h discoveryHead, source string, authorOnly bool) error {
	ok, err := dsc.SourceWritable(e.ctx, tx, h.ID, source, authorOnly)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err == nil && !ok {
		return e.override(tx, h)
	}
	return err
}

// searchSources cerca nei testi delle fonti che la persona può leggere (parametro `q`, almeno due caratteri).
// Restituisce al massimo 200 fonti, dalla più recente, con il passaggio trovato.
func (s *Server) searchSources(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	w.Header().Set("Cache-Control", "private, no-store")
	e, err := s.discoverySession(r, p)
	out := searchResponse{Hits: []dsc.SourceHit{}}
	if err == nil {
		id, query := r.PathValue("id"), strings.TrimSpace(r.URL.Query().Get("q"))
		err = s.discoveryTx(e, true, func(tx pgx.Tx) error {
			if !engine.IsUUID(id) {
				return engine.ErrNotFound
			}
			if _, err := e.load(tx, id, false); err != nil {
				return err
			}
			if utf8.RuneCountInString(query) < 2 || !dsc.Valid(query, 160) {
				return nil
			}
			var err error
			out.Hits, err = dsc.SearchSources(e.ctx, tx, id, query)
			return err
		})
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}
