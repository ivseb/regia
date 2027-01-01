package discovery

import (
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

// documentChoice è ciò che una persona fa sul documento: Key è la parte (vuota se ne aggiunge una), Piece un pezzo da
// togliere o rimettere, App un'applicazione, Request la richiesta che c'è già e che il documento arricchisce. Before è
// il testo che chi scrive aveva davanti.
type documentChoice struct {
	Key     string           `json:"key"`
	Title   string           `json:"title"`
	Text    string           `json:"text"`
	Before  string           `json:"before"`
	Piece   string           `json:"piece"`
	App     *dsc.DocumentApp `json:"app"`
	Request string           `json:"request"`
}

const maxPartText = 6000

// documentApp è ciò che Architettura sa di un'applicazione del documento, per chi guarda. Code dice se il suo codice si
// può leggere, Verdict e CodeNote che cosa si è visto l'ultima volta che si è guardato.
type documentApp struct {
	architecture.CensusApp
	Code     bool   `json:"code"`
	Verdict  string `json:"verdict,omitempty"`
	CodeNote string `json:"code_note,omitempty"`
}

type documentResponse struct {
	Document dsc.RequestDocument    `json:"document"`
	Census   map[string]documentApp `json:"census"`
}

// getDocument dà il documento di una Discovery e, per ogni applicazione del catalogo, ciò che chi guarda ne può sapere.
func (s *Server) getDocument(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	w.Header().Set("Cache-Control", "private, no-store")
	e, err := s.discoverySession(r, p)
	out := documentResponse{Census: map[string]documentApp{}}
	id := r.PathValue("id")
	if err == nil && !engine.IsUUID(id) {
		err = engine.ErrNotFound
	}
	if err == nil {
		err = s.discoveryTx(e, true, func(tx pgx.Tx) error {
			if _, err := e.load(tx, id, false); err != nil {
				return err
			}
			var err error
			if out.Document, err = dsc.LoadDocument(e.ctx, tx, id); err != nil {
				return err
			}
			return s.documentCensus(tx, e, id, &out)
		})
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) documentCensus(tx pgx.Tx, e *discoveryEnv, id string, out *documentResponse) error {
	named := func(id string) bool {
		return slices.ContainsFunc(out.Document.Apps, func(a dsc.DocumentApp) bool { return a.ID == id })
	}
	if !slices.ContainsFunc(out.Document.Apps, func(a dsc.DocumentApp) bool { return a.ID != "" }) {
		return nil
	}
	census, err := s.census(tx, e)
	if err != nil {
		return err
	}
	_, targets, err := s.readableCode(tx, e)
	if err != nil {
		return err
	}
	lookups, err := dsc.Lookups(e.ctx, tx, id)
	if err != nil {
		return err
	}
	for _, a := range census {
		if !named(a.ID) {
			continue
		}
		card := documentApp{CensusApp: a, Code: len(codeOf(targets, a.Key)) > 0}
		// La prima ricerca dell'elenco è la più recente.
		for _, l := range lookups {
			if l.Result.Reach == nil || l.State != "done" {
				continue
			}
			if seen := l.Result.Reach.App(a.ID); seen != nil && seen.Verdict != "" && seen.Verdict != dsc.ReachUnread {
				card.Verdict, card.CodeNote = seen.Verdict, seen.Note
				break
			}
		}
		out.Census[a.ID] = card
	}
	return nil
}

// editRequestDocument chiede il documento o ne cambia un pezzo; handled dice se l'azione era una di queste.
func (s *Server) editRequestDocument(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest, result *editResult) (handled, saved bool, err error) {
	c := &in.Document
	switch in.Action {
	case "document":
		saved, err = askDocument(tx, e, h.ID, in.Consent)
	case "document_part":
		err = saveDocumentPart(tx, e, h.ID, c)
	case "document_app":
		err = s.saveDocumentApp(tx, e, h.ID, c)
	case "document_drop":
		err = dropDocumentPiece(tx, e, h.ID, c.Piece)
	case "document_restore":
		saved, err = dsc.ClearDocumentEdit(e.ctx, tx, h.ID, c.Piece)
	case "document_request":
		result.ID, err = s.requestFromDocument(tx, e, h, c.Request)
		in.ID = result.ID
	default:
		return false, false, nil
	}
	return true, err == nil && (saved || in.Action != "document" && in.Action != "document_restore"), err
}

// askDocument mette in coda il documento. Nasce dal quadro: se manca, o poggia su un testo tolto, prima va scritto quello.
func askDocument(tx pgx.Tx, e *discoveryEnv, id string, consent bool) (bool, error) {
	if !consent {
		return false, engine.ErrForbidden
	}
	p, err := dsc.LoadPicture(e.ctx, tx, id)
	if err != nil {
		return false, err
	}
	if p.Built == nil || p.Gone {
		return false, engine.InvalidCode("validation.discovery.document_picture", "picture", "Prima aggiorna il quadro: il documento nasce da lì.")
	}
	return dsc.AskDocument(e.ctx, tx, id)
}

// saveDocumentPart salva una parte scritta a mano, o ne aggiunge una. Da qui in poi l'AI può solo proporne un'altra.
func saveDocumentPart(tx pgx.Tx, e *discoveryEnv, id string, c *documentChoice) error {
	c.Title, c.Text = strings.TrimSpace(c.Title), strings.TrimSpace(c.Text)
	d, err := dsc.LoadDocument(e.ctx, tx, id)
	if err != nil {
		return err
	}
	own := c.Key == ""
	if own {
		c.Key = dsc.OwnPart(db.NewID())
		if len(d.Parts) >= len(dsc.DocumentParts)+dsc.MaxOwnParts {
			return engine.InvalidCode("validation.discovery.document_parts", "title", "Il documento ha già troppe parti: togline una.")
		}
	}
	piece, ok := dsc.PartPiece(c.Key)
	if !ok {
		return engine.ErrNotFound
	}
	if own = !slices.Contains(dsc.DocumentParts, c.Key); own && !dsc.Valid(c.Title, 120) || !dsc.Valid(c.Text, maxPartText) {
		return engine.InvalidCode("validation.discovery.document_text", "text", "Scrivi il testo della parte, in 6.000 caratteri al massimo.")
	}
	edit := dsc.DocumentEdit{Piece: piece, Text: c.Text}
	if own {
		edit.Title = c.Title
	}
	if i := slices.IndexFunc(d.Parts, func(p dsc.DocumentPart) bool { return p.Key == c.Key }); i >= 0 {
		now := d.Parts[i]
		if now.Text != c.Before {
			return engine.ErrConflict
		}
		edit.Seen = now.Newer
		if edit.Seen == "" && now.By == "" {
			edit.Seen = now.Text
		}
		if edit.Seen == "" {
			if edit.Seen, err = seenText(tx, e, id, piece); err != nil {
				return err
			}
		}
	}
	return dsc.SetDocumentEdit(e.ctx, tx, id, edit)
}

// seenText è il testo dell'AI che chi ha scritto una parte aveva davanti l'ultima volta.
func seenText(tx pgx.Tx, e *discoveryEnv, id, piece string) (string, error) {
	edits, err := dsc.DocumentEdits(e.ctx, tx, id)
	if err != nil {
		return "", err
	}
	for _, x := range edits {
		if x.Piece == piece {
			return x.Seen, nil
		}
	}
	return "", nil
}

// saveDocumentApp salva ciò che una persona ha detto di un'applicazione. Chi indica quella del catalogo deve poterla
// vedere: il nome è quello di Architettura.
func (s *Server) saveDocumentApp(tx pgx.Tx, e *discoveryEnv, id string, c *documentChoice) error {
	if c.App == nil {
		return engine.ErrNotFound
	}
	a := *c.App
	a.Name, a.Note, a.Said, a.Differs, a.Cites = strings.TrimSpace(a.Name), strings.TrimSpace(a.Note), strings.TrimSpace(a.Said), "", nil
	if !a.Own {
		a.Said = ""
	}
	if a.ID != "" {
		el, err := s.Engine.Get(e.ctx, tx, e.actor, a.ID)
		if err != nil {
			return err
		}
		if e.off["architecture"] || el.TypeKey != architecture.AppType || el.StateCategory == "cancelled" {
			return engine.ErrNotFound
		}
		a.ID, a.Name = el.ID, el.Title
	}
	if !a.Valid() {
		return engine.InvalidCode("validation.discovery.document_app", "name", "Indica l’applicazione e che cosa le succede.")
	}
	d, err := dsc.LoadDocument(e.ctx, tx, id)
	if err != nil {
		return err
	}
	piece := dsc.AppPiece(a)
	if i := slices.IndexFunc(d.Apps, func(x dsc.DocumentApp) bool { return x.Piece == c.Piece }); i >= 0 {
		piece = c.Piece
		if !a.Own {
			a.Said = d.Apps[i].Said
		}
		a.Differs, a.Cites = d.Apps[i].Differs, d.Apps[i].Cites
	} else if c.Piece != "" {
		return engine.ErrConflict
	} else if len(d.Apps) >= dsc.MaxDocumentApps {
		return engine.InvalidCode("validation.discovery.document_apps", "name", "Il documento ha già troppe applicazioni: togline una.")
	}
	return dsc.SetDocumentEdit(e.ctx, tx, id, dsc.DocumentEdit{Piece: piece, App: &a})
}

// dropDocumentPiece toglie una parte o un'applicazione. Resta fra le cose tolte, da dove si può rimettere, e l'AI non la
// ripropone. Una parte aggiunta a mano si elimina del tutto.
func dropDocumentPiece(tx pgx.Tx, e *discoveryEnv, id, piece string) error {
	d, err := dsc.LoadDocument(e.ctx, tx, id)
	if err != nil {
		return err
	}
	for i := range d.Parts {
		if p := d.Parts[i]; "part:"+p.Key == piece {
			if p.Title != "" {
				_, err := dsc.ClearDocumentEdit(e.ctx, tx, id, piece)
				return err
			}
			return dsc.SetDocumentEdit(e.ctx, tx, id, dsc.DocumentEdit{Piece: piece, Dropped: true})
		}
	}
	for i := range d.Apps {
		if d.Apps[i].Piece == piece {
			return dsc.SetDocumentEdit(e.ctx, tx, id, dsc.DocumentEdit{Piece: piece, Dropped: true, App: &d.Apps[i]})
		}
	}
	return engine.ErrConflict
}

// requestFromDocument mette il documento in una bozza di richiesta. La prima volta la crea, nuova o a partire da una
// richiesta che c'è già (ref); poi scrive una versione nuova della stessa bozza, e quella di prima resta fra le versioni.
func (s *Server) requestFromDocument(tx pgx.Tx, e *discoveryEnv, h discoveryHead, ref string) (string, error) {
	d, err := dsc.LoadDocument(e.ctx, tx, h.ID)
	if err != nil {
		return "", err
	}
	if len(d.Parts) == 0 {
		return "", engine.ErrConflict
	}
	records, err := dsc.LatestRecords(e.ctx, tx, h.ID)
	if err != nil {
		return "", err
	}
	draft := dsc.Record{Content: dsc.Proposal{Title: h.Title, Document: true}}
	if i := slices.IndexFunc(records, func(r dsc.Record) bool { return r.Content.Document }); i >= 0 {
		if ref != "" {
			return "", engine.ErrConflict
		}
		draft = records[i]
	} else if ref != "" {
		if draft, err = s.attachRequest(tx, e, h, ref); err != nil {
			return "", err
		}
	}
	if draft.ID == "" {
		draft.ID = db.NewID()
	}
	c := draft.Content
	c.Confirmed, c.Apps = false, []dsc.ProposalApp{}
	fields, err := s.Engine.TypeFields(e.ctx, tx, demand.TypeKey)
	if err != nil {
		return "", err
	}
	parts := splitDocument(i18n.Lang(e.ctx), d, fields)
	c.Body = strings.TrimSpace(c.Base + "\n\n" + parts.body)
	if c.Body == "" {
		c.Body = c.Title // tutto è finito nei campi: la descrizione non resta vuota
	}
	c.Fields, c.Questions = fieldsOf(fields, parts.fields, draft.Content.Fields), parts.questions
	for _, a := range d.Apps {
		c.Apps = append(c.Apps, dsc.ProposalApp{ID: a.ID, Name: a.Name, Effect: a.Effect, Reason: a.Note})
	}
	if !c.Valid("candidate") {
		return "", engine.InvalidCode("validation.discovery.document_long", "text", "Il documento è troppo lungo per una richiesta: accorcia qualche parte.")
	}
	if draft.Version > 0 && sameRequest(c, draft.Content) {
		return draft.ID, nil // il documento non è cambiato: la bozza c'è già
	}
	return draft.ID, dsc.InsertNote(e.ctx, tx, h.ID, draft.ID, draft.Version+1, "candidate", c)
}

func sameRequest(a, b dsc.Proposal) bool {
	return a.Body == b.Body && slices.Equal(a.Apps, b.Apps) && slices.Equal(a.Fields, b.Fields) && slices.Equal(a.Questions, b.Questions)
}

// fieldsOf mette in fila i campi che il documento riempie, nell'ordine del modulo. Un campo già scritto dalla bozza di
// prima resta anche se ora il documento non lo riempie più: torna al testo che la richiesta aveva.
func fieldsOf(fields []engine.FieldView, texts map[string]string, before []dsc.ProposalField) []dsc.ProposalField {
	var out []dsc.ProposalField
	for _, f := range fields {
		i := slices.IndexFunc(before, func(x dsc.ProposalField) bool { return x.Key == f.Key })
		text, filled := texts[f.Key]
		if i < 0 && !filled {
			continue
		}
		x := dsc.ProposalField{Key: f.Key, Name: f.Name, Text: text}
		if i >= 0 {
			x.Base = before[i].Base
		}
		out = append(out, x)
	}
	return out
}

// attachRequest lega la bozza a una richiesta che c'è già. La prima versione della bozza è il testo di quella richiesta
// com'è adesso: ciò che arriva dal documento si aggiunge sotto, e chi manda vede la differenza prima di farlo.
func (s *Server) attachRequest(tx pgx.Tx, e *discoveryEnv, h discoveryHead, ref string) (dsc.Record, error) {
	out := dsc.Record{}
	if err := e.require(tx, h, publishesDiscovery); err != nil {
		return out, err
	}
	if e.off["demand"] || !e.actor.Has("element.write") {
		return out, engine.ErrForbidden
	}
	req, err := s.Engine.Get(e.ctx, tx, e.actor, ref)
	if err != nil {
		return out, err
	}
	if req.TypeKey != "business_request" {
		return out, engine.ErrNotFound
	}
	space, err := s.Engine.Rights(e.ctx, tx, e.actor, req.SpaceID)
	if err != nil {
		return out, err
	}
	// Chi partecipa alla Discovery leggerebbe il testo anche senza poter aprire la richiesta.
	if req.Confidential || space.Restricted {
		return out, engine.InvalidCode("validation.discovery.attach_private", "request", "Questa richiesta è riservata, o sta in uno spazio ad accesso ristretto: il suo testo non può entrare in una Discovery.")
	}
	blocked, err := dsc.RequestBlocked(e.ctx, tx, req.ID)
	if err != nil {
		return out, err
	}
	if blocked || req.StateCategory == "cancelled" || req.StateCategory == "done" || s.Engine.CheckEditable(e.ctx, tx, req) != nil {
		return out, engine.InvalidCode("validation.discovery.attach_closed", "request", "Questa richiesta è già stata valutata o chiusa: il suo testo non si cambia più.")
	}
	out.ID, out.Version = db.NewID(), 1
	out.Content = dsc.Proposal{Title: req.Title, Body: req.BodyText, Base: req.BodyText, Document: true}
	if strings.TrimSpace(req.BodyText) == "" {
		out.Content.Body = req.Title
	}
	fields, err := s.Engine.TypeFields(e.ctx, tx, demand.TypeKey)
	if err != nil {
		return out, err
	}
	for _, f := range fields {
		if len(f.Settings.FromDiscovery) > 0 {
			text, _ := req.Fields[f.Key].(string)
			out.Content.Fields = append(out.Content.Fields, dsc.ProposalField{Key: f.Key, Name: f.Name, Base: text})
		}
	}
	if !out.Content.Valid("candidate") {
		return out, engine.InvalidCode("validation.discovery.document_long", "text", "Il testo di questa richiesta è troppo lungo.")
	}
	if err := dsc.InsertNote(e.ctx, tx, h.ID, out.ID, 1, "candidate", out.Content); err != nil {
		return out, err
	}
	return out, recordPublication(tx, e, h.ID, out.ID, 1, req, out.Content)
}
