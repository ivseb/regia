package guided

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/ai/interview"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/guided"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/textextract"
)

const (
	// maxTurns chiude un racconto che non finisce più: da lì si continua a mano.
	maxTurns = 40
	// lastQuestion è lo scambio dopo il quale l'AI non fa altre domande.
	lastQuestion = 10
	maxSaid      = 8000
	maxFileText  = 60000
	// formPrefix distingue le voci del modulo dell'organizzazione dai campi della richiesta.
	formPrefix = "form."
	talkField  = "talk"
	// neededBy è la data entro cui serve la richiesta, quando la persona ne ha detta una.
	neededBy = "by"
)

var errTalkLimit = &ai.Error{Status: http.StatusConflict, Code: "ai.interview_limit", Msg: "Questa conversazione è arrivata al limite. La richiesta è salva: continua a scriverla a mano."}

// talkFile è il testo letto da un file della persona.
type talkFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// talkInput è ciò che la persona dice. Turn è il numero di scambi che vede: se nel frattempo ne è arrivato un altro, si rilegge.
type talkInput struct {
	Tenant  string    `json:"tenant"`
	Turn    int       `json:"turn"`
	Consent bool      `json:"consent"`
	Text    string    `json:"text"`
	Unknown bool      `json:"unknown"`
	File    *talkFile `json:"file"`
	// Entry è la voce del portale da cui si invierà: le sue domande obbligatorie entrano nel racconto.
	Entry string `json:"entry"`
}

// guidedFile legge il testo di un file caricato (campo file di multipart/form-data) e lo restituisce, senza salvarlo.
func (s *Server) guidedFile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Member: p.MemberID}, func(tx pgx.Tx) error {
		on, err := guidedEnabled(r.Context(), tx, p)
		if err == nil && !on {
			err = engine.ErrNotFound
		}
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, textextract.MaxInput+(1<<20))
	file, head, err := r.FormFile("file")
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "attachment.too_large", "file troppo grande")
		return
	}
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "attachment.missing", "manca il file (campo \"file\")")
		return
	}
	defer file.Close()
	text := textextract.Extract(io.Reader(file), head.Filename, head.Header.Get("Content-Type"), maxFileText+1)
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		s.EngineError(w, r, engine.InvalidCode("validation.guided.file_empty", "file", "da questo file non si ricava testo"))
	case n > maxFileText:
		s.EngineError(w, r, engine.InvalidCode("validation.guided.file_long", "file", "file troppo lungo: incolla solo la parte che serve"))
	default:
		shared.WriteJSON(w, http.StatusOK, talkFile{Name: head.Filename, Text: text})
	}
}

func (in *talkInput) check() error {
	in.Text = strings.TrimSpace(in.Text)
	if utf8.RuneCountInString(in.Text) > maxSaid {
		return engine.InvalidValue("text", "Scrivi al massimo 8000 caratteri per volta.")
	}
	if f := in.File; f != nil {
		f.Name, f.Text = strings.TrimSpace(f.Name), strings.TrimSpace(f.Text)
		if f.Name == "" || utf8.RuneCountInString(f.Name) > 240 || f.Text == "" || utf8.RuneCountInString(f.Text) > maxFileText {
			return engine.InvalidValue("file", "Il testo del file non è valido.")
		}
	}
	return nil
}

// guidedTalk riceve ciò che la persona dice, aggiorna i campi della richiesta e restituisce la bozza con la domanda
// successiva. Serve il consenso (consent) la prima volta che una persona parla in quella bozza. Il lavoro finisce e si
// salva anche se la pagina si chiude nel frattempo.
func (s *Server) guidedTalk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in talkInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.Quiet(r)
	if in.Tenant != p.TenantID {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	if err := in.check(); err != nil {
		s.EngineError(w, r, err)
		return
	}
	limit := s.Assistant.TimeFor(r.Context(), p.TenantID, 3*time.Minute)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), limit)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(limit + 10*time.Second))
	off, err := s.ModulesOff(ctx, p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	a, id := shared.ActorOf(r, p), r.PathValue("id")
	var turn guided.Turn
	var ask interview.Input
	err = s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true, Member: p.MemberID}, func(tx pgx.Tx) (err error) {
		turn, ask, err = s.talkQuestion(ctx, tx, p, a, id, in)
		return err
	})
	if err != nil {
		s.talkError(w, r, err)
		return
	}
	out, cost, err := (&interview.Assistant{Models: s.Assistant}).Next(ctx, p.TenantID, a, s.MemberLang(r, p), ask)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	turn.Cost, turn.Reply, turn.Question, turn.About, turn.Choices = cost, out.Reply, out.Question, out.About, out.Choices
	turn.AskWho, turn.AskText = out.Ask.Who, out.Ask.Message
	var d *guidedDraft
	err = s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{Member: p.MemberID}, func(tx pgx.Tx) (err error) {
		if err = s.saveTalk(ctx, tx, p, a, id, turn, out); err != nil {
			return err
		}
		d, err = s.guideFull(ctx, tx, a, id, off)
		return err
	})
	if err != nil {
		s.talkError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, d)
}

func (s *Server) talkError(w http.ResponseWriter, r *http.Request, err error) {
	var limit *ai.Error
	if errors.As(err, &limit) {
		s.AiError(w, r, err)
		return
	}
	s.EngineError(w, r, err)
}

// talkable legge la bozza e controlla che il racconto possa andare avanti dallo scambio n.
func (s *Server) talkable(ctx context.Context, tx pgx.Tx, p *auth.Principal, a engine.Actor, id string, n int, lock bool) (*guidedDraft, error) {
	on, err := guidedEnabled(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, engine.ErrNotFound
	}
	d, err := s.guideRead(ctx, tx, a, id, lock)
	if err != nil {
		return nil, err
	}
	if len(d.Turns) != n || d.Published != "" || d.PortalID != "" || d.Stage != "idea" {
		return nil, engine.ErrConflict
	}
	return d, nil
}

// talkQuestion prepara lo scambio e ciò che il modello deve leggere.
func (s *Server) talkQuestion(ctx context.Context, tx pgx.Tx, p *auth.Principal, a engine.Actor, id string, in talkInput) (guided.Turn, interview.Input, error) {
	turn := guided.Turn{N: in.Turn + 1, AuthorID: a.MemberID, Said: in.Text, Unknown: in.Unknown}
	var ask interview.Input
	d, err := s.talkable(ctx, tx, p, a, id, in.Turn, false)
	if err != nil {
		return turn, ask, err
	}
	if !in.Consent && !slices.ContainsFunc(d.Turns, func(t guided.Turn) bool { return t.AuthorID == a.MemberID }) {
		return turn, ask, engine.ErrForbidden
	}
	if len(d.Turns) >= maxTurns {
		return turn, ask, errTalkLimit
	}
	if len(d.Turns) == 0 {
		turn.Said, turn.Unknown = d.Answers["idea"], false
	}
	if in.File != nil {
		turn.File, turn.FileText = in.File.Name, in.File.Text
	}
	if turn.Said == "" && !turn.Unknown && turn.File == "" {
		return turn, ask, engine.InvalidValue("text", "Scrivi qualcosa, oppure scegli un file.")
	}
	for _, t := range append(slices.Clone(d.Turns), turn) {
		ask.Turns = append(ask.Turns, interview.Turn{Said: t.Said, Unknown: t.Unknown, File: t.File, FileText: t.FileText, Question: t.Question, About: t.About})
	}
	edited, err := guided.EditedFields(ctx, tx, id)
	if err != nil {
		return turn, ask, err
	}
	for k := range edited {
		ask.Edited = append(ask.Edited, k)
	}
	slices.Sort(ask.Edited)
	ask.Filled, ask.Last = map[string]string{}, len(ask.Turns) >= lastQuestion
	for k, v := range d.Answers {
		if k != "idea" && k != neededBy {
			ask.Filled[k] = v
		}
	}
	if in.Entry != "" {
		ask.Form, err = s.formQuestions(ctx, tx, a, in.Entry)
	}
	return turn, ask, err
}

// saveTalk scrive lo scambio e i campi proposti. Ciò che una persona ha corretto intanto non si tocca.
func (s *Server) saveTalk(ctx context.Context, tx pgx.Tx, p *auth.Principal, a engine.Actor, id string, turn guided.Turn, out interview.Output) error {
	d, err := s.talkable(ctx, tx, p, a, id, turn.N-1, true)
	if err != nil {
		return err
	}
	edited, err := guided.EditedFields(ctx, tx, id)
	if err != nil {
		return err
	}
	for _, values := range []map[string]string{out.Fields, out.Form} {
		for k, v := range values {
			if !edited[k] {
				d.Answers[k] = v
			}
		}
	}
	if out.By != "" && !edited["constraint"] {
		d.Answers[neededBy] = out.By
	}
	if err = guided.InsertTurn(ctx, tx, id, turn); err != nil {
		return err
	}
	if err = guided.SaveRevision(ctx, tx, id, d.Revision+1, d.Answers); err != nil {
		return err
	}
	said := turn.Said
	if said == "" {
		said = turn.File
	}
	if err = guided.InsertEdit(ctx, tx, id, d.Revision+1, a.MemberID, talkField, said); err != nil {
		return err
	}
	return guidedAudit(ctx, tx, a, id, talkField, d.Revision+1)
}

// formKinds sono i tipi di campo che si possono riempire da un racconto.
var formKinds = []string{"string", "text", "enum", "date", "integer", "number", "boolean"}

// formFields sono le voci del modulo che si possono chiedere a voce: senza condizioni e non riservate a chi lavora la richiesta.
func (s *Server) formFields(ctx context.Context, tx pgx.Tx, a engine.Actor, entry string) ([]engine.FieldView, error) {
	portal, err := s.Report.Portal(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	out := []engine.FieldView{}
	for _, e := range portal.Entries {
		if e.Key != entry || e.Type != demand.TypeKey {
			continue
		}
		for _, f := range e.Fields {
			if f.VisibleWhen == "" && (f.Required || f.RequiredFrom == "") && slices.Contains(formKinds, f.DataType) {
				out = append(out, f)
			}
		}
	}
	return out, nil
}

func (s *Server) formQuestions(ctx context.Context, tx pgx.Tx, a engine.Actor, entry string) ([]interview.Question, error) {
	fields, err := s.formFields(ctx, tx, a, entry)
	if err != nil {
		return nil, err
	}
	out := []interview.Question{}
	for _, f := range fields {
		q := interview.Question{Key: formPrefix + f.Key, Label: f.Name, Help: f.Help, Kind: f.DataType, Required: f.Required}
		for _, o := range f.Options {
			if !o.Archived {
				q.Options = append(q.Options, o.Name)
			}
		}
		if f.DataType == "boolean" {
			q.Options = []string{formYes, formNo}
		}
		out = append(out, q)
	}
	return out, nil
}

const (
	formYes = "Sì"
	formNo  = "No"
)

// portalFields sono i dati liberi del modulo del portale: le chiavi le decide l'organizzazione.
type portalFields map[string]any

// fillPortal aggiunge ai dati del modulo la data e le voci ricavate dal racconto.
func (s *Server) fillPortal(ctx context.Context, tx pgx.Tx, a engine.Actor, d *guidedDraft, entry string, data portalFields) error {
	if len(d.Turns) == 0 {
		return nil
	}
	if d.Answers[neededBy] != "" {
		data["desired_date"] = d.Answers[neededBy]
	}
	fields, err := s.formFields(ctx, tx, a, entry)
	if err != nil {
		return err
	}
	values := portalFields{}
	for _, f := range fields {
		if v := formValue(f, d.Answers[formPrefix+f.Key]); v != nil {
			values[f.Key] = v
		}
	}
	data["fields"] = values
	return nil
}

// formValue porta il testo di una voce nel valore che il modulo si aspetta; nil se non ce n'è uno valido.
func formValue(f engine.FieldView, text string) any {
	if text == "" {
		return nil
	}
	var v any
	switch f.DataType {
	case "enum":
		i := slices.IndexFunc(f.Options, func(o engine.OptionView) bool { return !o.Archived && o.Name == text })
		if i < 0 {
			return nil
		}
		v = f.Options[i].ID
	case "integer", "number":
		n, err := strconv.ParseFloat(strings.ReplaceAll(text, ",", "."), 64)
		if err != nil {
			return nil
		}
		v = n
	case "boolean":
		return text == formYes
	default:
		v = text
	}
	if f.Multi {
		return []any{v}
	}
	return v
}

// guideFull legge la bozza completa, con le persone, le ultime modifiche e il contesto.
func (s *Server) guideFull(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, off map[string]bool) (*guidedDraft, error) {
	d, err := s.guideRead(ctx, tx, a, id, false)
	if err != nil {
		return nil, err
	}
	d.People, err = guided.People(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	d.Recent, err = guided.RecentEdits(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return d, s.guidedContext(ctx, tx, a, d, !off["architecture"])
}
