package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/ai"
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
type discoveryHead struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Goal     string    `json:"goal"`
	Access   string    `json:"access"`
	Rev      int       `json:"rev"`
	Archived bool      `json:"archived"`
	Changed  time.Time `json:"changed"`
	Unread   bool      `json:"unread"`
}
type discoveryPerson struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Access string `json:"access"`
}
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
		mux.HandleFunc(route, inTenant(s.discoveryHTTP))
	}
	mux.HandleFunc("POST "+path+"/{id}/assist", inTenant(s.discoveryAssist))
}
func (s *Server) discoverySession(r *http.Request, p *auth.Principal) (*discoveryEnv, error) {
	if p.MemberID == "" || p.TokenID != "" || p.AuthMethod == "oauth" || p.MemberType != "standard" {
		return nil, engine.ErrForbidden
	}
	e := &discoveryEnv{ctx: r.Context(), p: p, actor: actorOf(r, p), admin: p.Can("tenant.admin")}
	if e.admin && p.SessionID != "" {
		e.session = dsc.Hash(p.SessionID)
	}
	return e, nil
}
func (s *Server) discoveryTx(e *discoveryEnv, read bool, fn func(pgx.Tx) error) error {
	return s.db.InTenant(e.ctx, e.p.TenantID, db.TenantOpts{Member: e.p.MemberID, ReadOnly: read}, func(tx pgx.Tx) error {
		var err error
		e.off, err = offModules(e.ctx, tx)
		if err != nil {
			return err
		}
		if e.off["discovery"] {
			return engine.ErrNotFound
		}
		if _, err = tx.Exec(e.ctx, `select set_config('regia.discovery_override',$1,true)`, e.session); err != nil {
			return err
		}
		return fn(tx)
	})
}
func (s *Server) discoveryHTTP(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	quiet(r)
	w.Header().Set("Cache-Control", "private, no-store")
	e, err := s.discoverySession(r, p)
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	var in discoveryRequest
	read := r.Method == http.MethodGet
	if !read {
		if !decodeJSON(w, r, &in) {
			return
		}
		if in.Tenant != p.TenantID {
			s.engineError(w, r, engine.ErrForbidden)
			return
		}
	}
	id, entry := r.PathValue("id"), r.PathValue("entry")
	var out any
	err = s.discoveryTx(e, read, func(tx pgx.Tx) error {
		if id == "" {
			if read {
				_, offset := pageParams(r)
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
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}

const discoveryRole = `case
 when exists(select from discovery_overrides o where o.discovery_id=d.id and o.member_id=app_member() and o.session_hash=current_setting('regia.discovery_override',true) and o.expires>now()) then 'admin'
 when d.owner_id=app_member() then 'owner'
 else coalesce((select access from discovery_members where discovery_id=d.id and member_id=app_member()),'') end`

func (e *discoveryEnv) load(tx pgx.Tx, id string, lock bool) (h discoveryHead, err error) {
	q := `select d.id::text,d.title,d.goal,` + discoveryRole + `,d.rev,d.archived,d.changed,coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev from discoveries d where d.id=$1 and discovery_visible(d.id)`
	if lock {
		q += " for update"
	}
	err = tx.QueryRow(e.ctx, q, id).Scan(&h.ID, &h.Title, &h.Goal, &h.Access, &h.Rev, &h.Archived, &h.Changed, &h.Unread)
	if err == nil && h.Access == "" {
		err = engine.ErrNotFound
	}
	return
}
func (e *discoveryEnv) index(tx pgx.Tx, q string, offset int) (any, error) {
	var create, model bool
	var repos []string
	err := tx.QueryRow(e.ctx, `select exists(select from discovery_config where app_member()=any(creators)),coalesce((select ai from discovery_config),true),coalesce((select repositories from discovery_config),'{}')`).Scan(&create, &model, &repos)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(e.ctx, `select id::text,title,left(goal,200),`+discoveryRole+`,rev,archived,changed,coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev from discoveries d where discovery_visible(id) and position(lower($1) in lower(title))>0 order by archived,changed desc,id limit 51 offset $2`, strings.TrimSpace(q), offset)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[discoveryHead])
	if err != nil {
		return nil, err
	}
	out := map[string]any{"items": items, "create": e.admin || create, "admin": e.admin}
	if e.admin {
		out["repositories"] = repos
		out["configured"] = model
		rows, err = tx.Query(e.ctx, `select id::text,display_name,'creator' from members where id=any((select creators from discovery_config)::uuid[]) order by display_name`)
		if err != nil {
			return nil, err
		}
		out["creators"], err = pgx.CollectRows(rows, pgx.RowToStructByPos[discoveryPerson])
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
	var ok bool
	if err := tx.QueryRow(e.ctx, `select exists(select from members where id=$1 and status='active' and member_type='standard')`, id).Scan(&ok); err != nil {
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
		err = tx.QueryRow(e.ctx, `insert into discoveries(owner_id,title,goal) select app_member(),$1,$2 where $3 or exists(select from discovery_config where app_member()=any(creators)) returning id::text`, strings.TrimSpace(in.Title), strings.TrimSpace(in.Text), e.admin).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrForbidden
		}
	case "settings", "grant", "remove":
		if !e.admin {
			return nil, engine.ErrForbidden
		}
		if _, err = tx.Exec(e.ctx, `insert into discovery_config default values on conflict do nothing`); err != nil {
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
			_, err = tx.Exec(e.ctx, `update discovery_config set ai=$1,repositories=$2`, in.Consent, in.Repositories)
		} else {
			if !engine.IsUUID(in.Member) {
				return nil, engine.ErrNotFound
			}
			if in.Action == "grant" {
				if err = e.member(tx, in.Member); err != nil {
					return nil, err
				}
			}
			_, err = tx.Exec(e.ctx, `update discovery_config set creators=case when $2 then array_append(array_remove(creators,$1::uuid),$1) else array_remove(creators,$1) end`, in.Member, in.Action == "grant")
		}
	default:
		return nil, engine.ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	return map[string]string{"id": id}, e.auditDiscovery(tx, id, in.Action, map[string]any{"member": in.Member, "ai": in.Consent})
}
func (e *discoveryEnv) override(tx pgx.Tx, id, reason string) (any, error) {
	if !e.admin || e.session == "" || !dsc.Valid(reason, 500) || len(strings.TrimSpace(reason)) < 10 {
		return nil, engine.ErrForbidden
	}
	_, err := tx.Exec(e.ctx, `insert into discovery_overrides(discovery_id,member_id,session_hash,reason,expires)
 select id,app_member(),$2,$3,now()+interval '15 min' from discoveries where id=$1
 on conflict(tenant_id,discovery_id,member_id,session_hash) do update set reason=excluded.reason,expires=excluded.expires`, id, e.session, reason)
	if err != nil {
		return nil, err
	}
	if _, err = e.load(tx, id, false); err != nil {
		return nil, err
	}
	return map[string]string{"id": id}, e.auditDiscovery(tx, id, "override", map[string]any{"reason": reason, "minutes": 15})
}

const recordQuery = `select n.id::text,n.kind,n.version,m.display_name,n.added,n.content from discovery_notes n join members m on m.id=n.author_id where n.discovery_id=$1 `
const sourceQuery = `select s.id::text,s.version,m.display_name,s.title,s.kind,s.private,s.added,s.author_id=app_member(),s.body from discovery_sources s join members m on m.id=s.author_id where s.discovery_id=$1 `

func (e *discoveryEnv) history(tx pgx.Tx, id, entry string) (any, error) {
	if !engine.IsUUID(entry) {
		return nil, engine.ErrNotFound
	}
	rows, err := tx.Query(e.ctx, sourceQuery+`and s.id=$2 order by s.version desc limit 10`, id, entry)
	if err != nil {
		return nil, err
	}
	sources, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dsc.Source])
	if err != nil {
		return nil, err
	}
	rows, err = tx.Query(e.ctx, recordQuery+`and n.id=$2 order by n.version desc limit 50`, id, entry)
	if err != nil {
		return nil, err
	}
	records, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dsc.Record])
	if err != nil {
		return nil, err
	}
	if len(records)+len(sources) == 0 {
		return nil, engine.ErrNotFound
	}
	return map[string]any{"records": records, "sources": sources}, nil
}
func (s *Server) discoveryView(tx pgx.Tx, e *discoveryEnv, h discoveryHead) (any, error) {
	rows, err := tx.Query(e.ctx, `select member_id::text,display_name,access from (select owner_id member_id,'owner' access from discoveries where id=$1 union all select member_id,access from discovery_members where discovery_id=$1) a join members m on m.id=a.member_id order by access='owner' desc,display_name`, h.ID)
	if err != nil {
		return nil, err
	}
	people, err := pgx.CollectRows(rows, pgx.RowToStructByPos[discoveryPerson])
	if err != nil {
		return nil, err
	}
	rows, err = tx.Query(e.ctx, `select distinct on(s.id) s.id::text,s.version,m.display_name,s.title,s.kind,s.private,s.added,s.author_id=app_member(),'' from discovery_sources s join members m on m.id=s.author_id where discovery_id=$1 order by s.id,s.version desc`, h.ID)
	if err != nil {
		return nil, err
	}
	sources, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dsc.Source])
	if err != nil {
		return nil, err
	}
	slices.SortFunc(sources, func(a, b dsc.Source) int { return b.At.Compare(a.At) })
	rows, err = tx.Query(e.ctx, `select distinct on(n.id) n.id::text,n.kind,n.version,m.display_name,n.added,n.content from discovery_notes n join members m on m.id=n.author_id where discovery_id=$1 order by n.id,n.version desc`, h.ID)
	if err != nil {
		return nil, err
	}
	notes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dsc.Record])
	if err != nil {
		return nil, err
	}
	slices.SortFunc(notes, func(a, b dsc.Record) int { return b.At.Compare(a.At) })
	var model bool
	var repos []string
	if err = tx.QueryRow(e.ctx, `select coalesce((select ai from discovery_config),true),coalesce((select repositories from discovery_config),'{}')`).Scan(&model, &repos); err != nil {
		return nil, err
	}
	if !e.admin || s.gh == nil || e.off["devsecops"] {
		repos = nil
	}
	reason := ""
	switch {
	case !model:
		reason = "local"
	case s.ai == nil:
		reason = "service"
	default:
		_, settings, x := s.ai.Resolve(e.ctx, tx, ai.FeatureDrafts)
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
			budget, x := s.ai.Budget(e.ctx, tx)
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
	return map[string]any{"space": h, "people": people, "sources": sources, "records": notes, "links": links, "ai": reason == "", "ai_reason": reason, "configure": e.admin, "repositories": repos,
		"demand": !e.off["demand"] && e.actor.Has("element.write"), "projects": !e.off["projects"] && e.actor.Has("projects.plan"),
		"knowledge": !e.off["knowledge"], "architecture": !e.off["architecture"] && e.actor.Has("element.read"),
		"repository": len(repos) > 0}, nil
}
