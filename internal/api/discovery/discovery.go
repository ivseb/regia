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
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

type discoveryRequest struct {
	Tenant       string            `json:"tenant"`
	Rev          int               `json:"rev"`
	Action       string            `json:"action"`
	Member       string            `json:"member"`
	Group        string            `json:"group"`
	HolderUnit   string            `json:"holder_unit"`
	Reason       string            `json:"reason"`
	Until        string            `json:"until"`
	Unit         string            `json:"unit"`
	Sponsor      string            `json:"sponsor"`
	Access       string            `json:"access"`
	Kind         string            `json:"kind"`
	ID           string            `json:"id"`
	Version      int               `json:"version"`
	Title        string            `json:"title"`
	Text         string            `json:"text"`
	Private      bool              `json:"private"`
	Consent      bool              `json:"consent"`
	Repositories []string          `json:"repositories"`
	Content      dsc.Proposal      `json:"content"`
	Selected     []string          `json:"selected"`
	Project      string            `json:"project"`
	Mapping      map[string]string `json:"mapping"`
	Notebook     notebookRequest   `json:"notebook"`
	Assistant    assistantSettings `json:"assistant"`
	Verdict      dsc.Verdict       `json:"verdict"`
	Lookup       dsc.Lookup        `json:"lookup"`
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
	mux.HandleFunc("POST "+path+"/{id}/assist", shared.InTenant(s.discoveryAssist))
	mux.HandleFunc("GET "+path+"/{id}/chats", shared.InTenant(s.listChats))
	mux.HandleFunc("GET "+path+"/{id}/chats/{chat}", shared.InTenant(s.getChat))
	mux.HandleFunc("DELETE "+path+"/{id}/chats/{chat}", shared.InTenant(s.deleteChat))
	mux.HandleFunc("GET "+path+"/{id}/suggestions", shared.InTenant(s.listSuggestions))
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
		if err = dsc.SetOverrideSession(e.ctx, tx, e.session); err != nil {
			return err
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
		if !read && in.Action == "override" {
			out, err = e.override(tx, id, in.Text)
			return err
		}
		h, err := e.load(tx, id, !read)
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
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = engine.ErrNotFound
		}
		s.EngineError(w, r, err)
		return
	}
	switch in.Action {
	case "read":
		s.readSoon(r.Context())
	case "lookup":
		s.lookSoon(r.Context())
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
	create, repos, err := dsc.CreatorsAndRepositories(e.ctx, tx)
	if err != nil {
		return nil, err
	}
	items, err := dsc.ListHeads(e.ctx, tx, strings.TrimSpace(q), offset)
	if err != nil {
		return nil, err
	}
	base := indexResponse{Items: items, Create: e.admin || create, Admin: e.admin}
	if !e.admin {
		return base, nil
	}
	creators, err := dsc.ListCreators(e.ctx, tx)
	return adminIndexResponse{indexResponse: base, Repositories: repos, Creators: creators}, err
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
	id := e.p.TenantID
	var err error
	switch in.Action {
	case "create":
		if !dsc.Valid(in.Title, 160) || !dsc.Valid(in.Text, 2400) {
			return nil, engine.InvalidValue("title", "Indica titolo e obiettivo.")
		}
		id, err = dsc.CreateSpace(e.ctx, tx, strings.TrimSpace(in.Title), strings.TrimSpace(in.Text), e.admin)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrForbidden
		}
	case "settings", "grant", "remove":
		if !e.admin {
			return nil, engine.ErrForbidden
		}
		if err = dsc.EnsureConfig(e.ctx, tx); err != nil {
			return nil, err
		}
		if in.Action == "settings" {
			if len(in.Repositories) > 100 {
				return nil, engine.ErrForbidden
			}
			for _, repo := range in.Repositories {
				if _, public := github.PublicDiscoveryRepo(repo); public {
					continue
				}
				if !dsc.Valid(repo, 200) || strings.Count(repo, "/") != 1 || strings.ContainsAny(repo, ":?#%\\") {
					return nil, engine.InvalidValue("repository", "Usa organizzazione/repository o un URL pubblico https://github.com/organizzazione/repository.")
				}
			}
			if in.Repositories == nil {
				in.Repositories = []string{}
			}
			err = dsc.SetRepositories(e.ctx, tx, in.Repositories)
		} else {
			if !engine.IsUUID(in.Member) {
				return nil, engine.ErrNotFound
			}
			if in.Action == "grant" {
				if err = e.member(tx, in.Member); err != nil {
					return nil, err
				}
			}
			err = dsc.SetCreator(e.ctx, tx, in.Member, in.Action == "grant")
		}
	default:
		return nil, engine.ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	return map[string]string{"id": id}, e.auditDiscovery(tx, id, in.Action, startAudit{Member: in.Member})
}

func (e *discoveryEnv) override(tx pgx.Tx, id, reason string) (any, error) {
	if !e.admin || e.session == "" || !dsc.Valid(reason, 500) || len(strings.TrimSpace(reason)) < 10 {
		return nil, engine.ErrForbidden
	}
	err := dsc.UpsertOverride(e.ctx, tx, id, e.session, reason)
	if err != nil {
		return nil, err
	}
	if _, err = e.load(tx, id, false); err != nil {
		return nil, err
	}
	return map[string]string{"id": id}, e.auditDiscovery(tx, id, "override", overrideAudit{Reason: reason, Minutes: 15})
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
	links, err := s.discoveryLinks(tx, e, h.ID)
	if err != nil {
		return nil, err
	}
	live, _, err := e.analysisVisibility(tx)
	if err != nil {
		return nil, err
	}
	return viewResponse{Production: live && producedBy(repos, targets, ""), Space: h, People: people, Sources: sources, Records: notes, Links: links,
		Topics: notebook.Topics, Leads: notebook.Leads, Materials: notebook.Materials, Decisions: notebook.Decisions, Needs: notebook.Needs, Readings: readings, Assistant: assistant, Lookups: lookups,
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
