package discovery

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

type discoveryRequest struct {
	Tenant     string            `json:"tenant"`
	Rev        int               `json:"rev"`
	Action     string            `json:"action"`
	Member     string            `json:"member"`
	Group      string            `json:"group"`
	HolderUnit string            `json:"holder_unit"`
	Reason     string            `json:"reason"`
	Until      string            `json:"until"`
	Unit       string            `json:"unit"`
	Sponsor    string            `json:"sponsor"`
	Access     string            `json:"access"`
	Kind       string            `json:"kind"`
	ID         string            `json:"id"`
	Version    int               `json:"version"`
	Title      string            `json:"title"`
	Text       string            `json:"text"`
	Private    bool              `json:"private"`
	Consent    bool              `json:"consent"`
	Content    dsc.Proposal      `json:"content"`
	Selected   []string          `json:"selected"`
	Project    string            `json:"project"`
	Mapping    map[string]string `json:"mapping"`
	Notebook   notebookRequest   `json:"notebook"`
	Assistant  assistantSettings `json:"assistant"`
	Verdict    dsc.Verdict       `json:"verdict"`
	Lookup     dsc.Lookup        `json:"lookup"`
	Picture    pictureChoice     `json:"picture"`
	Talk       talkChoice        `json:"talk"`
	Reach      []string          `json:"reach"`
	Link       reachLinkRequest  `json:"link"`
	Intent     intentRequest     `json:"intent"`
	Document   documentChoice    `json:"document"`
	Request    requestDetails    `json:"request"`
}

// requestDetails sono i dati che chi manda la richiesta completa o conferma: quelli della domanda e i campi.
type requestDetails struct {
	Data   demand.Data        `json:"data"`
	Fields demand.FieldValues `json:"fields"`
}

type discoveryHead = dsc.Head

type discoveryEnv struct {
	ctx     context.Context
	p       *auth.Principal
	actor   engine.Actor
	off     map[string]bool
	admin   bool
	session string
}

func (s *Server) discoveryRoutes(mux *http.ServeMux) {
	const path = "/api/v1/discovery"
	for _, route := range []string{"GET " + path, "POST " + path, "GET " + path + "/{id}", "POST " + path + "/{id}", "GET " + path + "/{id}/history/{entry}"} {
		mux.HandleFunc(route, shared.InTenant(s.discoveryHTTP))
	}
	mux.HandleFunc("GET "+path+"/settings", shared.InTenant(s.getSettings))
	mux.HandleFunc("PUT "+path+"/settings", shared.InTenant(s.putSettings))
	mux.HandleFunc("POST "+path+"/{id}/assist", shared.InTenant(s.discoveryAssist))
	mux.HandleFunc("GET "+path+"/{id}/chats", shared.InTenant(s.listChats))
	mux.HandleFunc("GET "+path+"/{id}/chats/{chat}", shared.InTenant(s.getChat))
	mux.HandleFunc("DELETE "+path+"/{id}/chats/{chat}", shared.InTenant(s.deleteChat))
	mux.HandleFunc("GET "+path+"/{id}/suggestions", shared.InTenant(s.listSuggestions))
	mux.HandleFunc("GET "+path+"/{id}/document", shared.InTenant(s.getDocument))
	mux.HandleFunc("GET "+path+"/{id}/search", shared.InTenant(s.searchSources))
	mux.HandleFunc("POST "+path+"/{id}/files", shared.InTenant(s.uploadSource))
	mux.HandleFunc("GET "+path+"/{id}/files/{source}", shared.InTenant(s.downloadSource))
}

func (s *Server) discoverySession(r *http.Request, p *auth.Principal) (*discoveryEnv, error) {
	if p.MemberID == "" || p.TokenID != "" || p.AuthMethod == "oauth" || p.MemberType != "standard" {
		return nil, engine.ErrForbidden
	}
	e := &discoveryEnv{ctx: r.Context(), p: p, actor: shared.ActorOf(r, p), admin: p.Can("tenant.admin")}
	if e.admin && p.SessionID != "" {
		e.session = dsc.Hash(p.SessionID)
	}
	return e, nil
}

func (s *Server) discoveryTx(e *discoveryEnv, read bool, fn func(pgx.Tx) error) error {
	return s.DB.InTenant(e.ctx, e.p.TenantID, db.TenantOpts{Member: e.p.MemberID, ReadOnly: read}, func(tx pgx.Tx) error {
		var err error
		e.off, err = shared.OffModules(e.ctx, tx)
		if err != nil {
			return err
		}
		if e.off["discovery"] {
			return engine.ErrNotFound
		}
		return fn(tx)
	})
}

func (s *Server) discoveryHTTP(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	w.Header().Set("Cache-Control", "private, no-store")
	e, err := s.discoverySession(r, p)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	var in discoveryRequest
	read := r.Method == http.MethodGet
	if !read {
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		if in.Tenant != p.TenantID {
			s.EngineError(w, r, engine.ErrForbidden)
			return
		}
	}
	id, entry := r.PathValue("id"), r.PathValue("entry")
	var out any
	var h discoveryHead
	err = s.discoveryTx(e, read, func(tx pgx.Tx) error {
		if id == "" {
			if read {
				_, offset := shared.PageParams(r)
				out, err = e.index(tx, r.URL.Query().Get("q"), offset)
			} else {
				out, err = e.start(tx, in)
			}
			return err
		}
		if !engine.IsUUID(id) {
			return engine.ErrNotFound
		}
		h, err = e.load(tx, id, !read)
		if err != nil {
			return err
		}
		switch {
		case entry != "":
			out, err = e.history(tx, id, entry)
		case read:
			out, err = s.discoveryView(tx, e, h)
		case h.Rev != in.Rev && !slices.Contains(entryActions, in.Action):
			return engine.ErrConflict
		default:
			out, err = s.discoveryEdit(tx, e, h, in)
		}
		return err
	})
	if err == nil && read && h.Outside && !h.Opened {
		err = s.recordAdminRead(e, h)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = engine.ErrNotFound
		}
		s.EngineError(w, r, err)
		return
	}
	switch in.Action {
	case "create":
		s.nameSoon(r.Context())
	case "read":
		s.readSoon(r.Context())
	case "lookup":
		s.lookSoon(r.Context())
	case "picture":
		s.pictureSoon(r.Context())
	case "document":
		s.documentSoon(r.Context())
	}
	shared.WriteJSON(w, 200, out)
}

func (e *discoveryEnv) load(tx pgx.Tx, id string, lock bool) (h discoveryHead, err error) {
	h, err = dsc.LoadHead(e.ctx, tx, id, lock)
	if err == nil && h.Access == "" {
		err = engine.ErrNotFound
	}
	return
}

func (e *discoveryEnv) index(tx pgx.Tx, q string, offset int) (any, error) {
	requests, err := demand.CanOpenRequests(e.ctx, tx, e.actor)
	if err != nil {
		return nil, err
	}
	create, _, err := dsc.CreateAndRepositories(e.ctx, tx, requests)
	if err != nil {
		return nil, err
	}
	items, err := dsc.ListHeads(e.ctx, tx, strings.TrimSpace(q), offset)
	if err != nil {
		return nil, err
	}
	return indexResponse{Items: items, Create: e.admin || create}, nil
}

func (e *discoveryEnv) auditDiscovery(tx pgx.Tx, id, op string, extra any) error {
	return audit.AppendPayload(e.ctx, tx, audit.Event{ActorAccountID: e.actor.AccountID, ActorMemberID: e.actor.MemberID, IP: e.actor.IP, Action: "discovery." + op, EntityType: "discovery", EntityID: id}, extra)
}

func (e *discoveryEnv) member(tx pgx.Tx, id string) error {
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	ok, err := dsc.IsActiveStandardMember(e.ctx, tx, id)
	if err != nil {
		return err
	}
	if !ok {
		return engine.ErrNotFound
	}
	return nil
}

func (e *discoveryEnv) start(tx pgx.Tx, in discoveryRequest) (any, error) {
	if in.Action != "create" {
		return nil, engine.ErrForbidden
	}
	// Si comincia da un racconto oppure dai soli file, che arrivano subito dopo: «files» lo dichiara.
	if in.Title != "" && !dsc.Valid(in.Title, 160) || !dsc.Valid(in.Text, 2400) && (in.Kind != "files" || strings.TrimSpace(in.Text) != "") {
		return nil, engine.InvalidValue("text", "Racconta da dove si parte.")
	}
	requests, err := demand.CanOpenRequests(e.ctx, tx, e.actor)
	if err != nil {
		return nil, err
	}
	id, err := dsc.CreateSpace(e.ctx, tx, strings.TrimSpace(in.Title), strings.TrimSpace(in.Text), e.admin, requests)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	return map[string]string{"id": id}, e.auditDiscovery(tx, id, "create", startAudit{Member: e.actor.MemberID})
}

// recordAdminRead lascia nel registro la prima apertura di una Discovery a cui chi amministra non partecipa: può vederla
// sempre, senza dire perché, ma si sa che l'ha aperta.
func (s *Server) recordAdminRead(e *discoveryEnv, h discoveryHead) error {
	return s.discoveryTx(e, false, func(tx pgx.Tx) error {
		if err := dsc.MarkRead(e.ctx, tx, h.ID, h.Rev); err != nil {
			return err
		}
		return e.auditDiscovery(tx, h.ID, "admin_read", nil)
	})
}

// mayChange chiede a chi amministra, prima di modificare una Discovery a cui non partecipa, perché lo fa: una volta per
// sessione, e resta nel registro. I lavori in background partono da una modifica già motivata.
func (e *discoveryEnv) mayChange(tx pgx.Tx, h discoveryHead) error {
	if !h.Outside || e.session == "" {
		return nil
	}
	if done, err := dsc.HasOverride(e.ctx, tx, h.ID, e.session); err != nil || done {
		return err
	}
	reason := clip.Runes(engine.ByAdminReasonOf(e.ctx), 500)
	if reason == "" {
		return engine.ErrByAdminReasonFor("discovery.change", h.Owner)
	}
	if err := dsc.SaveOverride(e.ctx, tx, h.ID, e.session, reason); err != nil {
		return err
	}
	return e.auditDiscovery(tx, h.ID, "override", overrideAudit{Reason: reason})
}

func (e *discoveryEnv) history(tx pgx.Tx, id, entry string) (any, error) {
	if !engine.IsUUID(entry) {
		return nil, engine.ErrNotFound
	}
	sources, err := dsc.SourceVersions(e.ctx, tx, id, entry)
	if err != nil {
		return nil, err
	}
	records, err := dsc.RecordVersions(e.ctx, tx, id, entry)
	if err != nil {
		return nil, err
	}
	topics, err := dsc.TopicVersions(e.ctx, tx, id, entry)
	if err != nil {
		return nil, err
	}
	if len(records)+len(sources)+len(topics) == 0 {
		// Una cosa da capire mai riscritta non ha versioni precedenti, ma c'è.
		if err := checkTopic(tx, e, id, entry); err != nil {
			return nil, err
		}
	}
	return historyResponse{Records: records, Sources: sources, Topics: topics}, nil
}

func (s *Server) discoveryView(tx pgx.Tx, e *discoveryEnv, h discoveryHead) (any, error) {
	people, err := dsc.ListPeople(e.ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	sources, err := dsc.LatestSources(e.ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(sources, func(a, b dsc.Source) int { return b.At.Compare(a.At) })
	notes, err := dsc.LatestRecords(e.ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(notes, func(a, b dsc.Record) int { return b.At.Compare(a.At) })
	repos, targets, err := s.readableCode(tx, e)
	if err != nil {
		return nil, err
	}
	lookups, err := dsc.Lookups(e.ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	reason, routes := s.aiReason(tx, e)
	if routes[ai.FeatureDiscoveryCode].Disabled {
		repos = nil
	}
	notebook, err := dsc.LoadNotebook(e.ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	readings, err := dsc.Readings(e.ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	assistant, err := dsc.LoadAssistant(e.ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	assistant.CanRead = reason == "" && !routes[ai.FeatureDiscoveryRead].Disabled
	picture, err := dsc.LoadPicture(e.ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	document, err := dsc.DocumentProgress(e.ctx, tx, h.ID, picture.Rev)
	if err != nil {
		return nil, err
	}
	replies, err := dsc.Replies(e.ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	links, err := s.discoveryLinks(tx, e, h.ID)
	if err != nil {
		return nil, err
	}
	live, _, err := e.analysisVisibility(tx)
	if err != nil {
		return nil, err
	}
	return viewResponse{Production: live && producedBy(repos, targets, ""), Space: h, People: people, Sources: sources, Records: notes, Links: links,
		Topics: notebook.Topics, Leads: notebook.Leads, Materials: notebook.Materials, Decisions: notebook.Decisions, Needs: notebook.Needs, Readings: readings, Assistant: assistant, Lookups: lookups, Picture: picture, Document: document, Replies: replies,
		AI: reason == "", AIReason: reason, Configure: e.admin, Repositories: repos,
		Demand: !e.off["demand"] && e.actor.Has("element.write"), Projects: !e.off["projects"] && e.actor.Has("projects.plan"),
		Knowledge: !e.off["knowledge"], Architecture: !e.off["architecture"] && e.actor.Has("element.read"),
		Repository: len(repos) > 0}, nil
}

// aiReason dice perché l'AI non è disponibile, vuoto se si può usare, e come sono impostate le singole funzioni.
func (s *Server) aiReason(tx pgx.Tx, e *discoveryEnv) (string, map[string]ai.Route) {
	reason := ""
	var routes map[string]ai.Route
	// L'AI di Discovery segue l'impostazione dell'organizzazione: non c'è un interruttore proprio del modulo.
	switch {
	case s.Assistant == nil:
		reason = "service"
	default:
		_, settings, x := s.Assistant.Resolve(e.ctx, tx, ai.FeatureDiscovery)
		routes = settings.Routes
		switch {
		case x != nil && !settings.Enabled:
			reason = "organisation"
		case settings.Routes[ai.FeatureDiscovery].Disabled:
			reason = "drafts"
		case errors.Is(x, ai.ErrBilling):
			reason = "billing"
		case x != nil:
			reason = "model"
		default:
			budget, x := s.Assistant.Budget(e.ctx, tx)
			if x != nil {
				reason = "service"
			} else if budget.State == ai.BudgetBlocked {
				reason = "budget"
			}
		}
	}
	return reason, routes
}
