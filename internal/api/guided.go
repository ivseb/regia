package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"regia/internal/ai"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/report"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

type guidedEdit struct {
	Revision int       `json:"revision"`
	Author   string    `json:"author"`
	Field    string    `json:"field"`
	Text     string    `json:"text"`
	At       time.Time `json:"at"`
}
type guidedPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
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
	mux.HandleFunc("GET "+b, inTenant(s.guidedIndex))
	mux.HandleFunc("PUT /api/v1/tenant/guided-drafts", adminSession(s.guidedConfigure))
	mux.HandleFunc("POST "+b, inTenant(s.guidedWrite))
	mux.HandleFunc("GET "+b+"/{id}", inTenant(s.guidedWrite))
	mux.HandleFunc("PATCH "+b+"/{id}", inTenant(s.guidedWrite))
	mux.HandleFunc("DELETE "+b+"/{id}", inTenant(s.guidedWrite))
	mux.HandleFunc("POST "+b+"/{id}/suggest", inTenant(s.guidedSuggest))
}

func guidedAudit(ctx context.Context, tx pgx.Tx, a engine.Actor, id, op string, rev int) error {
	return audit.Append(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Action: "demand.guide", EntityType: "guided_draft", EntityID: id, Payload: map[string]any{"action": op, "revision": rev}})
}
func (s *Server) guidedConfigure(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in guidedSetting
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Tenant == "" {
		s.engineError(w, r, engine.InvalidValue("tenant", "Indica l’organizzazione della bozza."))
		return
	}
	if in.Tenant != p.TenantID {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	ctx := r.Context()
	tenantJSON(s, w, r, p, false, 200, func(tx pgx.Tx) (guidedSetting, error) {
		if _, err := tx.Exec(ctx, `insert into guided_settings(enabled) values($1) on conflict (tenant_id) do update set enabled=excluded.enabled`, in.Enabled); err != nil {
			return in, err
		}
		op := "off"
		if in.Enabled {
			op = "on"
		}
		return in, guidedAudit(ctx, tx, actorOf(r, p), p.TenantID, op, 0)
	})
}
func guidedEnabled(ctx context.Context, tx pgx.Tx, p *auth.Principal) (bool, error) {
	if p.MemberID == "" || p.TokenID != "" || !(p.Can("element.write") || p.Can("portal.submit")) {
		return false, engine.ErrForbidden
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists(select from guided_settings where enabled)`).Scan(&ok)
	return ok, err
}

func (s *Server) guidedIndex(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	a := actorOf(r, p)
	type summary struct {
		ID        string    `json:"id"`
		Title     string    `json:"title"`
		Stage     string    `json:"stage"`
		Owner     string    `json:"owner"`
		At        time.Time `json:"at"`
		Published bool      `json:"published"`
		Source    string    `json:"source,omitempty"`
	}
	type result struct {
		Enabled bool      `json:"enabled"`
		Items   []summary `json:"items"`
	}
	tenantJSON(s, w, r, p, true, 200, func(tx pgx.Tx) (result, error) {
		enabled, err := guidedEnabled(ctx, tx, p)
		out := result{enabled, []summary{}}
		if err != nil || !enabled {
			return out, err
		}
		rows, err := tx.Query(ctx, `select d.id::text, left(coalesce(nullif(d.answers->>'title',''),d.answers->>'idea',''),110), d.stage,m.display_name,d.updated_at,d.published_id is not null,coalesce(d.request_id::text,'')
  from guided_drafts d join members m on m.id=d.owner_id
  where (d.owner_id=$1 or d.collaborators @> array[$1::uuid]) and
   (d.stage='idea' or not exists(select from tenant_modules where module='projects' and not enabled))
  order by d.updated_at desc limit 100`, a.MemberID)
		if err != nil {
			return out, err
		}
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[summary])
		if err != nil {
			return out, err
		}
		for _, d := range all {
			if d.Source != "" {
				if _, err := s.eng.Get(ctx, tx, a, d.Source); err != nil {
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
	q := `select d.id::text,d.owner_id::text,d.stage,coalesce(d.request_id::text,''),coalesce(e.ref,''),d.revision,d.answers,
  coalesce(pd.id::text,''),coalesce(pd.entry_key,'')
 from guided_drafts d left join elements e on e.id=d.published_id
 left join portal_drafts pd on pd.id=d.portal_id and pd.tenant_id=d.tenant_id
 where d.id=$1 and (d.stage='idea' or not exists(select from tenant_modules where module='projects' and not enabled)) and (d.owner_id=$2 or $2=any(d.collaborators) or $3)`
	if lock {
		q += " for update of d"
	}
	err := tx.QueryRow(ctx, q, id, a.MemberID, a.Has("*")).Scan(&d.ID, &d.Owner, &d.Stage, &d.RequestID, &d.Published, &d.Revision, &d.Answers, &d.PortalID, &d.Entry)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if d.PortalID != "" && d.Owner != a.MemberID {
		d.PortalID = "-"
		d.Entry = ""
	}
	if d.RequestID != "" {
		el, err := s.eng.Get(ctx, tx, a, d.RequestID)
		if err != nil {
			return nil, err
		}
		d.Request = el.Key
	}
	if d.Published != "" {
		if _, err := s.eng.Get(ctx, tx, a, d.Published); err != nil {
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
	var id string
	stage := "idea"
	source := ""
	values := map[string]string{"idea": strings.TrimSpace(in.Text)}
	if strings.TrimSpace(in.Request) != "" {
		if !projects {
			return "", engine.ErrNotFound
		}
		el, err := s.eng.Get(ctx, tx, a, strings.TrimSpace(in.Request))
		if err != nil {
			return "", err
		}
		if el.TypeKey != demand.TypeKey || el.StateCategory == "cancelled" {
			return "", engine.ErrConflict
		}
		_, ok, err := s.proj.ProjectOfRequest(ctx, tx, a, el.ID)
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
		var previous map[string]string
		prior := tx.QueryRow(ctx, `select answers from guided_drafts where published_id=$1 limit 1`, el.ID).Scan(&previous)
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
	err := tx.QueryRow(ctx, `insert into guided_drafts(owner_id,stage,request_id,answers) values($1,$2,nullif($3,'')::uuid,$4) on conflict do nothing returning id::text`, a.MemberID, stage, source, values).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `select id::text from guided_drafts where request_id=$1 and (owner_id=$2 or $2=any(collaborators) or $3)`, source, a.MemberID, a.Has("*")).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.ErrConflict
		}
		return id, err
	}
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `insert into guided_edits(draft_id,revision,author_id,field,content) values($1,1,$2,'idea',$3)`, id, a.MemberID, values["idea"])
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
		_, err := tx.Exec(ctx, `delete from guided_drafts where id=$1`, d.ID)
		if err != nil {
			return nil, err
		}
		return nil, guidedAudit(ctx, tx, a, d.ID, field, d.Revision)
	case "invite", "revoke":
		if !engine.IsUUID(text) || text == d.Owner {
			return nil, engine.ErrNotFound
		}
		cmd := `update guided_drafts set collaborators=array_remove(collaborators,$2) where id=$1 and $2=any(collaborators)`
		if field == "invite" {
			cmd = `update guided_drafts set collaborators=array_append(collaborators,$2) where id=$1 and not ($2=any(collaborators)) and cardinality(collaborators)<12 and exists(select from members where id=$2 and status='active' and member_type in ('requester','standard'))`
		}
		tag, err := tx.Exec(ctx, cmd, d.ID, text)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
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
			draft, err := s.report.SaveDraft(ctx, tx, a, "", report.DraftInput{
				Entry: in.Entry, Type: demand.TypeKey, Title: title, Data: map[string]any{"description": text},
			})
			if err != nil {
				return nil, err
			}
			if _, err = tx.Exec(ctx, `update guided_drafts set portal_id=$2 where id=$1`, d.ID, draft.ID); err != nil {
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
		created, err = s.demand.Create(ctx, tx, a, demand.NewRequest{Title: title, Description: text})
		if err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, `update guided_drafts set published_id=$2 where id=$1`, d.ID, created.ID)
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
	if _, err := tx.Exec(ctx, `update guided_drafts set revision=$2,answers=$3,updated_at=now() where id=$1`, d.ID, d.Revision, d.Answers); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into guided_edits(draft_id,revision,author_id,field,content) values($1,$2,$3,$4,$5)`, d.ID, d.Revision, a.MemberID, field, text); err != nil {
		return nil, err
	}
	return created, guidedAudit(ctx, tx, a, d.ID, field, d.Revision)
}

func (s *Server) guidedWrite(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in guidedInput
	ctx := r.Context()
	read := r.Method == "GET"
	if !read {
		if !decodeJSON(w, r, &in) {
			return
		}
		if in.Tenant == "" {
			s.engineError(w, r, engine.InvalidValue("tenant", "Indica l’organizzazione della bozza."))
			return
		}
		if in.Tenant != p.TenantID || (r.Method == "POST" && in.Field != "") {
			s.engineError(w, r, engine.ErrForbidden)
			return
		}
		if r.Method == "DELETE" {
			in.Field = "delete"
		} else if in.Field == "delete" {
			s.engineError(w, r, engine.ErrForbidden)
			return
		}
	}
	a := actorOf(r, p)
	off, err := s.modulesOff(ctx, p.TenantID)
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	var created *engine.Element
	var out *guidedDraft
	err = s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: read, Member: p.MemberID}, func(tx pgx.Tx) error {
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
		rows, err := tx.Query(ctx, `select m.id::text,m.display_name from guided_drafts d join members m on m.id=any(d.collaborators) or m.id=d.owner_id where d.id=$1 order by m.id=d.owner_id desc,m.display_name`, id)
		if err != nil {
			return err
		}
		out.People, err = pgx.CollectRows(rows, pgx.RowToStructByPos[guidedPerson])
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `select e.revision,m.display_name,e.field,e.content,e.at from guided_edits e join members m on m.id=e.author_id where e.draft_id=$1 order by revision desc limit 25`, id)
		if err != nil {
			return err
		}
		out.Recent, err = pgx.CollectRows(rows, pgx.RowToStructByPos[guidedEdit])
		if err != nil {
			return err
		}
		return s.guidedContext(ctx, tx, a, out, !off["architecture"])
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	if created != nil {
		s.startSubmitAnalysis(r, p, created)
	}
	if in.Field == "delete" {
		w.WriteHeader(204)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) guidedSuggest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in guidedInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Tenant == "" {
		s.engineError(w, r, engine.InvalidValue("tenant", "Indica l’organizzazione della bozza."))
		return
	}
	if !in.Consent || in.Tenant != p.TenantID {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	quiet(r)
	a := actorOf(r, p)
	off, err := s.modulesOff(ctx, p.TenantID)
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	id := r.PathValue("id")
	lang := s.memberLang(r, p)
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
	if err = s.db.InTenant(ctx, p.TenantID, opts, check); err != nil {
		s.engineError(w, r, err)
		return
	}
	result, err := s.ai.Guidance(ctx, p.TenantID, a, input)
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	if err = s.db.InTenant(ctx, p.TenantID, opts, check); err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, 200, result)
}
