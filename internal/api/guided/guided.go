package guided

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/ai/interview"
	demandhttp "regia/internal/api/demand"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/guided"
	"regia/internal/modules/report"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

type guidedEdit = guided.Edit

type guidedPerson = guided.Person

type guidedDraft struct {
	ID        string            `json:"id"`
	Owner     string            `json:"owner"`
	Stage     string            `json:"stage"`
	RequestID string            `json:"-"`
	Request   string            `json:"request,omitempty"`
	Published string            `json:"published,omitempty"`
	PortalID  string            `json:"portal,omitempty"`
	Entry     string            `json:"entry,omitempty"`
	Revision  int               `json:"revision"`
	Answers   map[string]string `json:"answers"`
	People    []guidedPerson    `json:"people"`
	Recent    []guidedEdit      `json:"recent"`
	Advice    guideAdvice       `json:"advice"`
	// Turns è il racconto fatto con l'AI; vuoto se la bozza è scritta a mano.
	Turns []guided.Turn `json:"turns"`
}

type guidedInput struct {
	Entry    string `json:"entry"`
	Tenant   string `json:"tenant"`
	Revision int    `json:"revision"`
	Field    string `json:"field"`
	Text     string `json:"text"`
	Title    string `json:"title"`
	Request  string `json:"request"`
	Consent  bool   `json:"consent"`
}

// lastPortalStep porta all'ultimo passo del modulo, «Controlla e invia»: il portale si ferma al numero di passi che ha.
const lastPortalStep = 20

type guidedSetting struct {
	Tenant  string `json:"tenant"`
	Enabled bool   `json:"enabled"`
}

func (s *Server) guidedRoutes(mux *http.ServeMux) {
	const b = "/api/v1/demand/guides"
	mux.HandleFunc("GET "+b, shared.InTenant(s.guidedIndex))
	mux.HandleFunc("PUT /api/v1/tenant/guided-drafts", shared.AdminSession(s.guidedConfigure))
	mux.HandleFunc("POST "+b, shared.InTenant(s.guidedWrite))
	mux.HandleFunc("GET "+b+"/{id}", shared.InTenant(s.guidedWrite))
	mux.HandleFunc("PATCH "+b+"/{id}", shared.InTenant(s.guidedWrite))
	mux.HandleFunc("DELETE "+b+"/{id}", shared.InTenant(s.guidedWrite))
	mux.HandleFunc("POST "+b+"/{id}/suggest", shared.InTenant(s.guidedSuggest))
	mux.HandleFunc("POST "+b+"/{id}/talk", shared.InTenant(s.guidedTalk))
	mux.HandleFunc("POST "+b+"/file", shared.InTenant(s.guidedFile))
}

// guidedAuditPayload è il contenuto dell'evento di registro di una modifica della bozza guidata.
type guidedAuditPayload struct {
	Action   string `json:"action"`
	Revision int    `json:"revision"`
}

func guidedAudit(ctx context.Context, tx pgx.Tx, a engine.Actor, id, op string, rev int) error {
	return audit.AppendPayload(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Action: "demand.guide", EntityType: "guided_draft", EntityID: id},
		guidedAuditPayload{Action: op, Revision: rev})
}

// guidedConfigure accende o spegne le bozze guidate di richiesta per l'organizzazione; riservato a chi amministra.
// Il campo tenant deve essere l'organizzazione di chi chiama.
func (s *Server) guidedConfigure(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in guidedSetting
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.Tenant == "" {
		s.EngineError(w, r, engine.InvalidValue("tenant", "Indica l’organizzazione della bozza."))
		return
	}
	if in.Tenant != p.TenantID {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	ctx := r.Context()
	shared.TenantJSON(s.State, w, r, p, false, 200, func(tx pgx.Tx) (guidedSetting, error) {
		if err := guided.SetEnabled(ctx, tx, in.Enabled); err != nil {
			return in, err
		}
		op := "off"
		if in.Enabled {
			op = "on"
		}
		return in, guidedAudit(ctx, tx, shared.ActorOf(r, p), p.TenantID, op, 0)
	})
}

func guidedEnabled(ctx context.Context, tx pgx.Tx, p *auth.Principal) (bool, error) {
	if p.MemberID == "" || p.TokenID != "" || !(p.Can("element.write") || p.Can("portal.submit")) {
		return false, engine.ErrForbidden
	}
	return guided.IsEnabled(ctx, tx)
}

// guidedIndex dice se le bozze guidate sono accese e, se lo sono, elenca quelle della persona che chiama.
// Serve poter scrivere elementi o inviare richieste dal portale.
func (s *Server) guidedIndex(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	a := shared.ActorOf(r, p)
	type summary = guided.Summary
	type result struct {
		Enabled bool      `json:"enabled"`
		Items   []summary `json:"items"`
	}
	shared.TenantJSON(s.State, w, r, p, true, 200, func(tx pgx.Tx) (result, error) {
		enabled, err := guidedEnabled(ctx, tx, p)
		out := result{enabled, []summary{}}
		if err != nil || !enabled {
			return out, err
		}
		all, err := guided.Summaries(ctx, tx, a.MemberID)
		if err != nil {
			return out, err
		}
		for _, d := range all {
			if d.Source != "" {
				if _, err := s.Engine.Get(ctx, tx, a, d.Source); err != nil {
					if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
						continue
					}
					return out, err
				}
			}
			out.Items = append(out.Items, d)
		}
		return out, nil
	})
}

func (s *Server) guideRead(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, lock bool) (*guidedDraft, error) {
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	d := &guidedDraft{}
	row, err := guided.ReadDraft(ctx, tx, id, a.MemberID, a.Has("*"), lock)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d.ID, d.Owner, d.Stage, d.RequestID, d.Published, d.Revision, d.Answers, d.PortalID, d.Entry =
		row.ID, row.Owner, row.Stage, row.RequestID, row.Published, row.Revision, row.Answers, row.PortalID, row.Entry
	if d.PortalID != "" && d.Owner != a.MemberID {
		d.PortalID = "-"
		d.Entry = ""
	}
	if d.RequestID != "" {
		el, err := s.Engine.Get(ctx, tx, a, d.RequestID)
		if err != nil {
			return nil, err
		}
		d.Request = el.Key
	}
	if d.Published != "" {
		if _, err := s.Engine.Get(ctx, tx, a, d.Published); err != nil {
			if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
				d.Published = "-"
			} else {
				return nil, err
			}
		}
	}
	d.Turns, err = guided.Turns(ctx, tx, id)
	return d, err
}

func (s *Server) guideStart(ctx context.Context, tx pgx.Tx, a engine.Actor, in guidedInput, projects bool) (string, error) {
	stage := "idea"
	source := ""
	values := map[string]string{"idea": strings.TrimSpace(in.Text)}
	if strings.TrimSpace(in.Request) != "" {
		if !projects {
			return "", engine.ErrNotFound
		}
		el, err := s.guideSourceRequest(ctx, tx, a, in)
		if err != nil {
			return "", err
		}
		source = el.ID
		stage = "demand"
		values["title"] = el.Title
		values["idea"] = el.BodyText
		if err = carryPublishedAnswers(ctx, tx, el, values); err != nil {
			return "", err
		}
		if values["idea"] == "" {
			values["idea"] = el.Title
		}
	}
	if values["idea"] == "" || utf8.RuneCountInString(values["idea"]) > 8000 {
		return "", engine.InvalidValue("idea", "Inserisci un testo di massimo 8000 caratteri.")
	}
	id, err := guided.InsertDraft(ctx, tx, a.MemberID, stage, source, values)
	if errors.Is(err, pgx.ErrNoRows) {
		id, err = guided.DraftOfRequest(ctx, tx, source, a.MemberID, a.Has("*"))
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.ErrConflict
		}
		return id, err
	}
	if err != nil {
		return "", err
	}
	err = guided.InsertFirstEdit(ctx, tx, id, a.MemberID, values["idea"])
	if err != nil {
		return "", err
	}
	return id, guidedAudit(ctx, tx, a, id, "start", 1)
}

// guideSourceRequest legge la richiesta da cui parte la bozza e controlla che sia una richiesta attiva già diventata progetto.
func (s *Server) guideSourceRequest(ctx context.Context, tx pgx.Tx, a engine.Actor, in guidedInput) (*engine.Element, error) {
	el, err := s.Engine.Get(ctx, tx, a, strings.TrimSpace(in.Request))
	if err != nil {
		return nil, err
	}
	if el.TypeKey != demand.TypeKey || el.StateCategory == "cancelled" {
		return nil, engine.ErrConflict
	}
	_, ok, err := s.Projects.ProjectOfRequest(ctx, tx, a, el.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrConflict
	}
	return el, nil
}

// carryPublishedAnswers riporta nella bozza le risposte precedenti, ma solo quelle effettivamente pubblicate nel testo della richiesta.
func carryPublishedAnswers(ctx context.Context, tx pgx.Tx, el *engine.Element, values map[string]string) error {
	// Una richiesta approvata può essere letta da persone che non hanno mai
	// partecipato alla stesura. Trasferiamo solo risposte effettivamente pubblicate.
	previous, prior := guided.PreviousAnswers(ctx, tx, el.ID)
	if prior != nil && !errors.Is(prior, pgx.ErrNoRows) {
		return prior
	}
	if previous != nil {
		for _, k := range initialFields[1:] {
			if v := previous[k]; v != "" && strings.Contains(el.BodyText, v) {
				values[k] = v
			}
		}
		for _, k := range []string{"summary", "idea"} {
			if v := previous[k]; v != "" && strings.HasPrefix(el.BodyText, v) {
				values["idea"] = v
				break
			}
		}
	}
	return nil
}

// checkGuideEditAccess controlla revisione, stato di pubblicazione e proprietà prima di ogni modifica della bozza, nello stesso ordine di sempre.
func checkGuideEditAccess(a engine.Actor, d *guidedDraft, in guidedInput) error {
	if d.Revision != in.Revision || ((d.Published != "" || d.PortalID != "") && in.Field != "revoke" && in.Field != "delete") {
		return engine.ErrConflict
	}
	owner := d.Owner == a.MemberID || a.Has("*")
	if in.Field == "publish" || in.Field == "invite" || in.Field == "revoke" || in.Field == "delete" {
		if !owner {
			return engine.ErrForbidden
		}
	}
	return nil
}

func (s *Server) guideEdit(ctx context.Context, tx pgx.Tx, a engine.Actor, d *guidedDraft, in guidedInput) (*engine.Element, error) {
	var created *engine.Element
	if err := checkGuideEditAccess(a, d, in); err != nil {
		return nil, err
	}
	field := in.Field
	text := strings.TrimSpace(in.Text)
	switch field {
	case "delete":
		err := guided.DeleteDraft(ctx, tx, d.ID)
		if err != nil {
			return nil, err
		}
		return nil, guidedAudit(ctx, tx, a, d.ID, field, d.Revision)
	case "invite", "revoke":
		if err := changeGuideCollaborator(ctx, tx, d, field, text); err != nil {
			return nil, err
		}
		text = ""
	case "publish":
		var err error
		created, field, err = s.guidePublish(ctx, tx, a, d, in, text)
		if err != nil {
			return nil, err
		}
	default:
		if err := setGuideAnswer(d, field, text); err != nil {
			return nil, err
		}
	}
	d.Revision++
	if err := guided.SaveRevision(ctx, tx, d.ID, d.Revision, d.Answers); err != nil {
		return nil, err
	}
	if err := guided.InsertEdit(ctx, tx, d.ID, d.Revision, a.MemberID, field, text); err != nil {
		return nil, err
	}
	return created, guidedAudit(ctx, tx, a, d.ID, field, d.Revision)
}

// changeGuideCollaborator invita o revoca un collaboratore della bozza; il proprietario non si può toccare.
func changeGuideCollaborator(ctx context.Context, tx pgx.Tx, d *guidedDraft, field, text string) error {
	if !engine.IsUUID(text) || text == d.Owner {
		return engine.ErrNotFound
	}
	n, err := guided.ChangeCollaborator(ctx, tx, d.ID, text, field == "invite")
	if err != nil {
		return err
	}
	if n != 1 {
		return engine.ErrConflict
	}
	return nil
}

// guidePublish pubblica la bozza come richiesta, oppure come bozza del portale se è indicato un canale; restituisce la richiesta creata e il campo da registrare.
func (s *Server) guidePublish(ctx context.Context, tx pgx.Tx, a engine.Actor, d *guidedDraft, in guidedInput, text string) (created *engine.Element, field string, err error) {
	// Nel racconto è la persona a dire quando basta: ciò che manca lo chiede il modulo o chi valuta.
	if d.Stage != "idea" || (len(d.Turns) == 0 && guideAnalyze(d, nil, false).Next != "ready") {
		return nil, "publish", engine.ErrConflict
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > 180 || text == "" || utf8.RuneCountInString(text) > 18000 {
		return nil, "publish", engine.InvalidValue("title", "Verifica il titolo e il testo della richiesta.")
	}
	// Il canale del portale conserva il modulo configurato, i controlli di invio,
	// le campagne e gli allegati. Non esiste un secondo invio dalla guida.
	if in.Entry != "" {
		if a.MemberID != d.Owner {
			return nil, "publish", engine.ErrForbidden
		}
		// Data è il contenuto libero del modulo del portale: le chiavi dipendono dal canale configurato.
		data := portalFields{"description": text}
		if err := s.fillPortal(ctx, tx, a, d, in.Entry, data); err != nil {
			return nil, "publish", err
		}
		step := 0
		if len(d.Turns) > 0 {
			step = lastPortalStep
		}
		draft, err := s.Report.SaveDraft(ctx, tx, a, "", report.DraftInput{Entry: in.Entry, Type: demand.TypeKey, Title: title, Data: data, Step: step})
		if err != nil {
			return nil, "publish", err
		}
		if err = guided.SetPortalDraft(ctx, tx, d.ID, draft.ID); err != nil {
			return nil, "publish", err
		}
		d.Answers["title"] = title
		return nil, "portal", nil
	}
	if !a.Has("element.write") {
		return nil, "publish", engine.ErrForbidden
	}
	request := demand.NewRequest{Title: title, Description: text}
	if by := d.Answers[neededBy]; by != "" {
		request.DesiredDate = &by
	}
	if request.UnitID, err = demand.HomeUnit(ctx, tx, a.MemberID); err != nil {
		return nil, "publish", err
	}
	created, err = s.Demand.Create(ctx, tx, a, request)
	if err != nil {
		return nil, "publish", err
	}
	err = guided.SetPublished(ctx, tx, d.ID, created.ID)
	if err != nil {
		return nil, "publish", err
	}
	d.Answers["title"] = title
	return created, "publish", nil
}

// setGuideAnswer controlla campo e lunghezza di una risposta e la scrive nelle risposte della bozza.
func setGuideAnswer(d *guidedDraft, field, text string) error {
	_, fromForm := d.Answers[field]
	told := len(d.Turns) > 0 && (field == "weight" || (fromForm && strings.HasPrefix(field, formPrefix)))
	if !slices.Contains(guideFields(d.Stage), field) && field != "title" && field != "summary" && !told {
		return engine.ErrNotFound
	}
	max := interview.LimitOf(field)
	if field == "idea" {
		max = maxSaid
	}
	// Dal racconto può uscire una frase che non serve: la persona la toglie svuotandola.
	clear := text == "" && len(d.Turns) > 0 && field != "title" && field != "idea"
	if utf8.RuneCountInString(text) > max || (text == "" && !clear) {
		return engine.InvalidValue("text", "Verifica la lunghezza della risposta.")
	}
	if field == "constraint" {
		delete(d.Answers, neededBy) // la data ricavata dal racconto potrebbe non valere più
	}
	if clear {
		delete(d.Answers, field)
		return nil
	}
	d.Answers[field] = text
	return nil
}

// guidedWrite avvia (POST), legge (GET), modifica (PATCH) o elimina (DELETE) una bozza guidata di richiesta.
// Con PATCH il campo field indica che cosa cambia: una risposta, l'invito o la revoca di un collaboratore, oppure la pubblicazione della bozza come richiesta; revision è la revisione letta, per rilevare modifiche concorrenti. Se le bozze guidate non sono accese risponde «non trovato».
func (s *Server) guidedWrite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	read := r.Method == "GET"
	var in guidedInput
	if !read {
		var ok bool
		if in, ok = s.guidedWriteInput(w, r, p); !ok {
			return
		}
	}
	a := shared.ActorOf(r, p)
	off, err := s.ModulesOff(ctx, p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	var created *engine.Element
	var out *guidedDraft
	err = s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: read, Member: p.MemberID}, func(tx pgx.Tx) error {
		var x error
		created, out, x = s.guidedWriteTx(ctx, tx, r, p, a, in, off)
		return x
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if created != nil {
		(&demandhttp.Server{State: s.State}).StartSubmitAnalysis(r, p, created)
	}
	if in.Field == "delete" {
		w.WriteHeader(204)
		return
	}
	shared.WriteJSON(w, 200, out)
}

// guidedWriteInput legge e controlla il corpo di una richiesta di scrittura; false se ha già risposto con un errore.
func (s *Server) guidedWriteInput(w http.ResponseWriter, r *http.Request, p *auth.Principal) (guidedInput, bool) {
	var in guidedInput
	if !shared.DecodeJSON(w, r, &in) {
		return in, false
	}
	if in.Tenant == "" {
		s.EngineError(w, r, engine.InvalidValue("tenant", "Indica l’organizzazione della bozza."))
		return in, false
	}
	if in.Tenant != p.TenantID || (r.Method == "POST" && in.Field != "") {
		s.EngineError(w, r, engine.ErrForbidden)
		return in, false
	}
	if r.Method == "DELETE" {
		in.Field = "delete"
	} else if in.Field == "delete" {
		s.EngineError(w, r, engine.ErrForbidden)
		return in, false
	}
	return in, true
}

// guidedWriteTx esegue, in transazione, l'avvio o la modifica della bozza e rilegge la bozza completa da restituire.
func (s *Server) guidedWriteTx(ctx context.Context, tx pgx.Tx, r *http.Request, p *auth.Principal, a engine.Actor, in guidedInput, off map[string]bool) (created *engine.Element, out *guidedDraft, err error) {
	read := r.Method == "GET"
	enabled, err := guidedEnabled(ctx, tx, p)
	if err != nil {
		return nil, nil, err
	}
	if !enabled {
		return nil, nil, engine.ErrNotFound
	}
	id := r.PathValue("id")
	if r.Method == "POST" {
		id, err = s.guideStart(ctx, tx, a, in, !off["projects"])
		if err != nil {
			return nil, nil, err
		}
	} else if !read {
		d, err := s.guideRead(ctx, tx, a, id, true)
		if err != nil {
			return nil, nil, err
		}
		created, err = s.guideEdit(ctx, tx, a, d, in)
		if err != nil || in.Field == "delete" {
			return created, nil, err
		}
	}
	out, err = s.guideFull(ctx, tx, a, id, off)
	return created, out, err
}

// guidedSuggest chiede all'assistente un suggerimento per il prossimo passo di una bozza guidata.
// Serve il consenso esplicito (consent) e la revisione indicata deve essere quella attuale; una bozza già pubblicata non si può più guidare.
func (s *Server) guidedSuggest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in guidedInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.Tenant == "" {
		s.EngineError(w, r, engine.InvalidValue("tenant", "Indica l’organizzazione della bozza."))
		return
	}
	if !in.Consent || in.Tenant != p.TenantID {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	limit := s.Assistant.TimeFor(r.Context(), p.TenantID, 55*time.Second)
	ctx, cancel := context.WithTimeout(r.Context(), limit)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(limit + 5*time.Second))
	shared.Quiet(r)
	a := shared.ActorOf(r, p)
	off, err := s.ModulesOff(ctx, p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	id := r.PathValue("id")
	lang := s.MemberLang(r, p)
	var input ai.GuidanceInput
	check := func(tx pgx.Tx) error {
		enabled, err := guidedEnabled(ctx, tx, p)
		if err != nil {
			return err
		}
		if !enabled {
			return engine.ErrNotFound
		}
		d, err := s.guideRead(ctx, tx, a, id, false)
		if err != nil {
			return err
		}
		if d.Revision != in.Revision || d.Published != "" || d.PortalID != "" {
			return engine.ErrConflict
		}
		if err = s.guidedContext(ctx, tx, a, d, !off["architecture"]); err != nil {
			return err
		}
		input = ai.GuidanceInput{Scenario: d.Advice.Scenario, Stage: d.Stage, Answers: d.Answers, Focus: d.Advice.Focus, Multiple: d.Advice.Multi, Next: d.Advice.Next, Lang: lang}
		return nil
	}
	opts := db.TenantOpts{ReadOnly: true, Member: p.MemberID}
	if err = s.DB.InTenant(ctx, p.TenantID, opts, check); err != nil {
		s.EngineError(w, r, err)
		return
	}
	result, err := s.Assistant.Guidance(ctx, p.TenantID, a, input)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	if err = s.DB.InTenant(ctx, p.TenantID, opts, check); err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, 200, result)
}
