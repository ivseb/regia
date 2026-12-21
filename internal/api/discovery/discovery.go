package discovery

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	devsecopshttp "regia/internal/api/devsecops"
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
		case h.Rev != in.Rev:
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
	out := map[string]any{"items": items, "create": e.admin || create, "admin": e.admin}
	if e.admin {
		out["repositories"] = repos
		out["creators"], err = dsc.ListCreators(e.ctx, tx)
	}
	return out, err
}

func (e *discoveryEnv) auditDiscovery(tx pgx.Tx, id, op string, extra map[string]any) error {
	return audit.Append(e.ctx, tx, audit.Event{ActorAccountID: e.actor.AccountID, ActorMemberID: e.actor.MemberID, IP: e.actor.IP, Action: "discovery." + op, EntityType: "discovery", EntityID: id, Payload: extra})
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
	return map[string]string{"id": id}, e.auditDiscovery(tx, id, in.Action, map[string]any{"member": in.Member})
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
	return map[string]string{"id": id}, e.auditDiscovery(tx, id, "override", map[string]any{"reason": reason, "minutes": 15})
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
	if len(records)+len(sources) == 0 {
		return nil, engine.ErrNotFound
	}
	return map[string]any{"records": records, "sources": sources}, nil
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
	repos, targets, err := github.AllowedSources(e.ctx, tx, !e.off["architecture"], s.Engine, e.actor)
	if err != nil {
		return nil, err
	}
	if s.GitHub == nil || e.off["devsecops"] {
		repos = nil
		targets = nil
	}
	reason := ""
	// L'AI di Discovery segue l'impostazione dell'organizzazione: non c'è un interruttore proprio del modulo.
	switch {
	case s.Assistant == nil:
		reason = "service"
	default:
		_, settings, x := s.Assistant.Resolve(e.ctx, tx, ai.FeatureDrafts)
		switch {
		case x != nil && !settings.Enabled:
			reason = "organisation"
		case settings.Routes[ai.FeatureDrafts].Disabled:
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
	links, err := s.discoveryLinks(tx, e, h.ID)
	if err != nil {
		return nil, err
	}
	live, releases, err := e.analysisVisibility(tx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"production_scope": live, "release_scope": releases, "space": h, "people": people, "sources": sources, "records": notes, "links": links, "ai": reason == "", "ai_reason": reason, "configure": e.admin, "repositories": repos, "source_targets": targets,
		"demand": !e.off["demand"] && e.actor.Has("element.write"), "projects": !e.off["projects"] && e.actor.Has("projects.plan"),
		"knowledge": !e.off["knowledge"], "architecture": !e.off["architecture"] && e.actor.Has("element.read"),
		"repository": len(repos) > 0, "vulnerability_scope": devsecopshttp.SeesVulns(e.p)}, nil
}
