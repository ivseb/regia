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
	return d, nil
}

func (s *Server) guideStart(ctx context.Context, tx pgx.Tx, a engine.Actor, in guidedInput, projects bool) (string, error) {
	stage := "idea"
	source := ""
	values := map[string]string{"idea": strings.TrimSpace(in.Text)}
	if strings.TrimSpace(in.Request) != "" {
		if !projects {
			return "", engine.ErrNotFound
		}
		el, err := s.Engine.Get(ctx, tx, a, strings.TrimSpace(in.Request))
		if err != nil {
			return "", err
		}
		if el.TypeKey != demand.TypeKey || el.StateCategory == "cancelled" {
			return "", engine.ErrConflict
		}
		_, ok, err := s.Projects.ProjectOfRequest(ctx, tx, a, el.ID)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", engine.ErrConflict
		}
		source = el.ID
		stage = "demand"
		values["title"] = el.Title
		values["idea"] = el.BodyText
		// Una richiesta approvata può essere letta da persone che non hanno mai
		// partecipato alla stesura. Trasferiamo solo risposte effettivamente pubblicate.
		previous, prior := guided.PreviousAnswers(ctx, tx, el.ID)
		if prior != nil && !errors.Is(prior, pgx.ErrNoRows) {
			return "", prior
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

func (s *Server) guideEdit(ctx context.Context, tx pgx.Tx, a engine.Actor, d *guidedDraft, in guidedInput) (*engine.Element, error) {
	var created *engine.Element
	if d.Revision != in.Revision || ((d.Published != "" || d.PortalID != "") && in.Field != "revoke" && in.Field != "delete") {
		return nil, engine.ErrConflict
	}
	owner := d.Owner == a.MemberID || a.Has("*")
	field := in.Field
	text := strings.TrimSpace(in.Text)
	if field == "publish" || field == "invite" || field == "revoke" || field == "delete" {
		if !owner {
			return nil, engine.ErrForbidden
		}
	}
	switch field {
	case "delete":
		err := guided.DeleteDraft(ctx, tx, d.ID)
		if err != nil {
			return nil, err
		}
		return nil, guidedAudit(ctx, tx, a, d.ID, field, d.Revision)
	case "invite", "revoke":
		if !engine.IsUUID(text) || text == d.Owner {
			return nil, engine.ErrNotFound
		}
		n, err := guided.ChangeCollaborator(ctx, tx, d.ID, text, field == "invite")
		if err != nil {
			return nil, err
		}
		if n != 1 {
			return nil, engine.ErrConflict
		}
		text = ""
	case "publish":
		if d.Stage != "idea" || guideAnalyze(d, nil, false).Next != "ready" {
			return nil, engine.ErrConflict
		}
		title := strings.TrimSpace(in.Title)
		if title == "" || utf8.RuneCountInString(title) > 180 || text == "" || utf8.RuneCountInString(text) > 18000 {
			return nil, engine.InvalidValue("title", "Verifica il titolo e il testo della richiesta.")
		}
		// Il canale del portale conserva il modulo configurato, i controlli di invio,
		// le campagne e gli allegati. Non esiste un secondo invio dalla guida.
		if in.Entry != "" {
			if a.MemberID != d.Owner {
				return nil, engine.ErrForbidden
			}
			// Data è il contenuto libero del modulo del portale: le chiavi dipendono dal canale configurato.
			draft, err := s.Report.SaveDraft(ctx, tx, a, "", report.DraftInput{
				Entry: in.Entry, Type: demand.TypeKey, Title: title, Data: map[string]any{"description": text},
			})
			if err != nil {
				return nil, err
			}
			if err = guided.SetPortalDraft(ctx, tx, d.ID, draft.ID); err != nil {
				return nil, err
			}
			d.Answers["title"] = title
			field = "portal"
			break
		}
		if !a.Has("element.write") {
			return nil, engine.ErrForbidden
		}
		var err error
		created, err = s.Demand.Create(ctx, tx, a, demand.NewRequest{Title: title, Description: text})
		if err != nil {
			return nil, err
		}
		err = guided.SetPublished(ctx, tx, d.ID, created.ID)
		if err != nil {
			return nil, err
		}
		d.Answers["title"] = title
	default:
		if !slices.Contains(guideFields(d.Stage), field) && field != "title" && field != "summary" {
			return nil, engine.ErrNotFound
		}
		max := 1800
		switch field {
		case "title":
			max = 180
		case "idea":
			max = 8000
		case "summary":
			max = 4000
		}
		if utf8.RuneCountInString(text) > max || text == "" {
			return nil, engine.InvalidValue("text", "Verifica la lunghezza della risposta.")
		}
		d.Answers[field] = text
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

func (s *Server) guidedWrite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in guidedInput
	ctx := r.Context()
	read := r.Method == "GET"
	if !read {
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		if in.Tenant == "" {
			s.EngineError(w, r, engine.InvalidValue("tenant", "Indica l’organizzazione della bozza."))
			return
		}
		if in.Tenant != p.TenantID || (r.Method == "POST" && in.Field != "") {
			s.EngineError(w, r, engine.ErrForbidden)
			return
		}
		if r.Method == "DELETE" {
			in.Field = "delete"
		} else if in.Field == "delete" {
			s.EngineError(w, r, engine.ErrForbidden)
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
		enabled, err := guidedEnabled(ctx, tx, p)
		if err != nil {
			return err
		}
		if !enabled {
			return engine.ErrNotFound
		}
		id := r.PathValue("id")
		if r.Method == "POST" {
			id, err = s.guideStart(ctx, tx, a, in, !off["projects"])
			if err != nil {
				return err
			}
		} else if !read {
			d, err := s.guideRead(ctx, tx, a, id, true)
			if err != nil {
				return err
			}
			created, err = s.guideEdit(ctx, tx, a, d, in)
			if err != nil || in.Field == "delete" {
				return err
			}
		}
		out, err = s.guideRead(ctx, tx, a, id, false)
		if err != nil {
			return err
		}
		out.People, err = guided.People(ctx, tx, id)
		if err != nil {
			return err
		}
		out.Recent, err = guided.RecentEdits(ctx, tx, id)
		if err != nil {
			return err
		}
		return s.guidedContext(ctx, tx, a, out, !off["architecture"])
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
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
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
