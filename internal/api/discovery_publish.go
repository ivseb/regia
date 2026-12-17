package api

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	dsc "regia/internal/modules/discovery"
	"regia/internal/modules/projects"
	"slices"
	"strings"
)

type discoveryLink struct {
	ID           string              `json:"id"`
	Version      int                 `json:"version"`
	Confidential bool                `json:"confidential,omitempty"`
	Demand       string              `json:"demand,omitempty"`
	State        string              `json:"state,omitempty"`
	Decision     string              `json:"decision,omitempty"`
	Project      string              `json:"project,omitempty"`
	Transferred  bool                `json:"transferred"`
	CanProject   bool                `json:"can_project"`
	Changed      bool                `json:"changed"`
	Locked       bool                `json:"locked"`
	Decisions    []discoveryDecision `json:"decisions,omitempty"`
}
type discoveryDecision struct {
	Version  int    `json:"version"`
	Decision string `json:"decision"`
	Matches  bool   `json:"matches"`
	Open     bool   `json:"open"`
}
type publication struct {
	ID          string
	Version     int
	Request     string
	Fingerprint string
}

func (s *Server) discoveryLinks(tx pgx.Tx, e *discoveryEnv, id string) ([]discoveryLink, error) {
	out := []discoveryLink{}
	if e.off["demand"] {
		return out, nil
	}
	rows, err := tx.Query(e.ctx, `select distinct on(candidate_id) candidate_id::text,version,request_id::text,fingerprint from discovery_publications where discovery_id=$1 order by candidate_id,version desc`, id)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[publication])
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		link := discoveryLink{ID: item.ID, Version: item.Version, Locked: true}
		req, err := s.eng.Get(e.ctx, tx, e.actor, item.Request)
		if errors.Is(err, engine.ErrForbidden) || errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		link.Demand = req.Key
		link.Confidential = req.Confidential
		link.State = req.State
		link.Changed = item.Fingerprint != dsc.Hash(req.Title+"\n"+req.BodyText)
		rows, err = tx.Query(e.ctx, `select coalesce(g.version,0),a.status,coalesce(g.unchanged,false),exists(select from approval_conditions c where c.request_id=a.id and c.tenant_id=a.tenant_id and c.status='open') from approval_requests a left join discovery_gates g on g.tenant_id=a.tenant_id and g.approval_id=a.id where a.element_id=$1 and a.subject='stage_gate' order by a.requested_at desc,a.id desc limit 25`, req.ID)
		if err != nil {
			return nil, err
		}
		link.Decisions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[discoveryDecision])
		if err != nil {
			return nil, err
		}
		if len(link.Decisions) > 0 {
			link.Decision = link.Decisions[0].Decision
		}
		var pid string
		err = tx.QueryRow(e.ctx, `select project_id::text from project_requests where request_id=$1`, req.ID).Scan(&pid)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if pid == "" {
			if !e.off["projects"] && e.actor.Has("projects.plan") && link.Decision == "" {
				_, link.CanProject, err = s.proj.ProjectOfRequest(e.ctx, tx, e.actor, req.ID)
				if err != nil {
					return nil, err
				}
			}
			link.Locked = req.StateCategory == "cancelled" || req.StateCategory == "done" || link.Changed || !slices.Contains([]string{"", "deferred", "cancelled"}, link.Decision) || s.eng.CheckEditable(e.ctx, tx, req) != nil
		} else if !e.off["projects"] {
			p, x := s.eng.Get(e.ctx, tx, e.actor, pid)
			if x == nil {
				link.Project = p.Key
				if err = tx.QueryRow(e.ctx, `select exists(select from discovery_transfers where request_id=$1 and project_id=$2)`, req.ID, pid).Scan(&link.Transferred); err != nil {
					return nil, err
				}
			} else if !errors.Is(x, engine.ErrForbidden) && !errors.Is(x, engine.ErrNotFound) {
				return nil, x
			}
		}
		out = append(out, link)
	}
	return out, nil
}
func candidate(tx pgx.Tx, e *discoveryEnv, h discoveryHead, id string, version int) (dsc.Record, error) {
	if !engine.IsUUID(id) {
		return dsc.Record{}, engine.ErrNotFound
	}
	rows, err := tx.Query(e.ctx, recordQuery+`and n.kind='candidate' and n.id=$2 and ($3::int=0 or n.version=$3) order by n.version desc limit 1`, h.ID, id, version)
	if err != nil {
		return dsc.Record{}, err
	}
	return pgx.CollectOneRow(rows, pgx.RowToStructByPos[dsc.Record])
}
func (s *Server) publishDiscovery(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) ([]string, error) {
	if !e.actor.Has("element.write") || len(in.Selected) == 0 || len(in.Selected) > 20 {
		return nil, engine.ErrForbidden
	}
	ctx := e.ctx
	ids := slices.Clone(in.Selected)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	keys := []string{}
	for _, id := range ids {
		item, err := candidate(tx, e, h, id, 0)
		if err != nil {
			return nil, err
		}
		if !item.Content.Confirmed {
			return nil, engine.ErrConflict
		}
		title, text := strings.TrimSpace(item.Content.Title), item.Content.Publication()
		if !dsc.Valid(text, 18000) {
			return nil, engine.InvalidValue("text", "Riduci il testo della proposta.")
		}
		var prev publication
		err = tx.QueryRow(ctx, `select version,request_id::text,fingerprint from discovery_publications where discovery_id=$1 and candidate_id=$2 order by version desc limit 1`, h.ID, id).Scan(&prev.Version, &prev.Request, &prev.Fingerprint)
		var req *engine.Element
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			draft := demand.NewRequest{Title: title, Description: text, SponsorID: in.Sponsor}
			if in.Unit != "" {
				if !engine.IsUUID(in.Unit) {
					return nil, engine.ErrNotFound
				}
				draft.RequestingUnitID = &in.Unit
			}
			if in.Sponsor != "" {
				if err = e.member(tx, in.Sponsor); err != nil {
					return nil, err
				}
			}
			req, err = s.demand.Create(ctx, tx, e.actor, draft)
			if err != nil {
				return nil, err
			}
			if in.Private {
				if _, err = s.eng.SetConfidential(ctx, tx, e.actor, req.ID, true, nil, nil); err != nil {
					return nil, err
				}
			}
		case err != nil:
			return nil, err
		default:
			if _, err = tx.Exec(ctx, `select id from elements where id=$1 for update`, prev.Request); err != nil {
				return nil, err
			}
			req, err = s.eng.Get(ctx, tx, e.actor, prev.Request)
			if err != nil {
				return nil, err
			}
			if item.Version == prev.Version {
				keys = append(keys, req.Key)
				continue
			}
			var blocked bool
			err = tx.QueryRow(ctx, `select exists(select from project_requests where request_id=$1) or coalesce((select status not in('deferred','cancelled') from approval_requests where element_id=$1 and subject='stage_gate' order by requested_at desc,id desc limit 1),false)`, req.ID).Scan(&blocked)
			if err != nil {
				return nil, err
			}
			if blocked || req.StateCategory == "cancelled" || req.StateCategory == "done" || prev.Fingerprint != dsc.Hash(req.Title+"\n"+req.BodyText) {
				return nil, engine.ErrConflict
			}
			req, err = s.eng.Update(ctx, tx, e.actor, req.ID, engine.UpdateInput{Version: req.Version, Title: &title, BodyText: &text, Manual: true})
			if err != nil {
				return nil, err
			}
		}
		if _, err = tx.Exec(ctx, `insert into discovery_publications(discovery_id,candidate_id,version,request_id,request_version,fingerprint) values($1,$2,$3,$4,$5,$6)`, h.ID, id, item.Version, req.ID, req.Version, dsc.Hash(req.Title+"\n"+req.BodyText)); err != nil {
			return nil, err
		}
		keys = append(keys, req.Key)
	}
	return keys, nil
}
func (s *Server) discoveryDestination(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (*engine.Element, dsc.Proposal, discoveryLink, error) {
	var empty dsc.Proposal
	var link discoveryLink
	if !publishesDiscovery(h) || e.off["demand"] || e.off["projects"] || !e.actor.Has("projects.plan") {
		return nil, empty, link, engine.ErrForbidden
	}
	links, err := s.discoveryLinks(tx, e, h.ID)
	if err != nil {
		return nil, empty, link, err
	}
	for _, l := range links {
		if l.ID == in.ID {
			link = l
		}
	}
	if link.Demand == "" || link.Version != in.Version || link.Changed || link.Transferred {
		return nil, empty, link, engine.ErrConflict
	}
	if len(link.Decisions) > 0 {
		last := link.Decisions[0]
		if last.Open || !last.Matches || last.Version != link.Version || !slices.Contains([]string{"approved", "approved_with_conditions"}, last.Decision) {
			return nil, empty, link, engine.ErrConflict
		}
	}
	req, err := s.eng.Get(e.ctx, tx, e.actor, link.Demand)
	if err != nil {
		return nil, empty, link, err
	}
	if req.StateCategory == "cancelled" {
		return nil, empty, link, engine.ErrConflict
	}
	item, err := candidate(tx, e, h, in.ID, link.Version)
	return req, item.Content, link, err
}

type transferWP struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Application string `json:"app"`
}
type transferPlan struct {
	Project  string       `json:"project"`
	Content  dsc.Proposal `json:"content"`
	Existing []transferWP `json:"existing"`
	Revision int          `json:"revision"`
	Check    string       `json:"check"`
}

func (s *Server) discoveryPreview(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (transferPlan, error) {
	var out transferPlan
	req, content, l, err := s.discoveryDestination(tx, e, h, in)
	if err != nil {
		return out, err
	}
	if l.Project == "" {
		return out, engine.ErrNotFound
	}
	plan, err := s.proj.GetPlan(e.ctx, tx, e.actor, l.Project)
	if err != nil {
		return out, err
	}
	if !plan.CanEdit || plan.Baseline != nil {
		return out, engine.ErrForbidden
	}
	project, err := s.eng.Get(e.ctx, tx, e.actor, l.Project)
	if err != nil {
		return out, err
	}
	if err := projects.CheckTransferScope(e.ctx, tx, req.ID, project.ID); err != nil {
		return out, err
	}
	if project.StateCategory == "done" || project.StateCategory == "cancelled" {
		return out, engine.ErrConflict
	}
	if ok, x := s.proj.CanSetManager(e.ctx, tx, e.actor, project); x != nil || !ok {
		return out, engine.ErrForbidden
	}
	out.Project = l.Project
	out.Content = content
	out.Existing = []transferWP{}
	out.Revision, _, err = currentBrief(e.ctx, tx, project.ID)
	if err != nil {
		return out, err
	}
	for _, i := range plan.Items {
		if i.Kind != projects.TypeWorkPackage {
			continue
		}
		wp := transferWP{Key: i.Key, Title: i.Title}
		if i.ApplicationID != nil {
			app, x := s.eng.Get(e.ctx, tx, e.actor, *i.ApplicationID)
			if x == nil {
				wp.Application = app.Key
			}
		}
		out.Existing = append(out.Existing, wp)
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	out.Check = dsc.Hash(string(encoded))
	return out, nil
}
func (s *Server) transferDiscovery(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (string, error) {
	ctx := e.ctx
	req, _, link, err := s.discoveryDestination(tx, e, h, in)
	if err != nil {
		return "", err
	}
	if in.Action == "project" {
		if link.Project != "" {
			return link.Project, nil
		}
		p, _, x := s.proj.FromRequest(ctx, tx, e.actor, req.ID, strings.TrimSpace(in.Project))
		if x != nil {
			return "", x
		}
		if _, x = s.eng.Get(ctx, tx, e.actor, p.ID); x != nil {
			return "", x
		}
		return p.Key, nil
	}
	if link.Project == "" || in.Project != link.Project {
		return "", engine.ErrConflict
	}
	if _, err = tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('project-brief:'||app_tenant()::text,0))`); err != nil {
		return "", err
	}
	p, err := s.eng.Get(ctx, tx, e.actor, link.Project)
	if err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `select id from elements where id in($1,$2) order by id for update`, req.ID, p.ID); err != nil {
		return "", err
	}
	plan, err := s.discoveryPreview(tx, e, h, in)
	if err != nil {
		return "", err
	}
	if plan.Check != in.Text {
		return "", engine.ErrConflict
	}
	c := plan.Content
	for _, task := range c.Tasks {
		choice := in.Mapping[task.Title]
		if choice == "skip" {
			continue
		}
		var app *string
		if task.App != "" {
			if e.off["architecture"] {
				return "", engine.ErrForbidden
			}
			a, x := s.eng.Get(ctx, tx, e.actor, task.App)
			if x != nil {
				return "", x
			}
			if a.TypeKey != "application" {
				return "", engine.ErrNotFound
			}
			app = &a.ID
		}
		if choice != "create" {
			if !slices.ContainsFunc(plan.Existing, func(v transferWP) bool { return v.Key == choice && (task.App == "" || task.App == v.Application) }) {
				return "", engine.ErrConflict
			}
			continue
		}
		if slices.ContainsFunc(plan.Existing, func(v transferWP) bool {
			return strings.EqualFold(strings.TrimSpace(task.Title), strings.TrimSpace(v.Title)) || task.App != "" && task.App == v.Application
		}) {
			return "", engine.ErrConflict
		}
		w := projects.ItemInput{Kind: projects.TypeWorkPackage, Title: task.Title, ApplicationID: app, Start: task.Start, End: task.End}
		if task.Days > 0 {
			w.EffortDays = &task.Days
		}
		created, x := s.proj.CreateItem(ctx, tx, e.actor, p.ID, w)
		if x != nil {
			return "", x
		}
		in.Mapping[task.Title] = created.Key
	}
	brief := projectBrief{Title: c.Title, Summary: c.Body, Kind: "br", Origin: req.Key, Verifier: "role:business_owner", Sources: []briefSource{{ID: 1, Text: c.Publication()}}, Requirements: []briefRow{}, Systems: []briefRow{}, Questions: []briefRow{}}
	for _, text := range c.Requirements {
		brief.Requirements = append(brief.Requirements, briefRow{Ref: 1, Text: text, Test: c.Criteria, Create: true})
	}
	if err = s.applyBriefRows(ctx, tx, e.actor, p, &brief); err != nil {
		return "", err
	}
	ident := fingerprintBrief(brief.Sources, "")
	if ident.signature == nil {
		ident.signature = []int64{}
	}
	var known string
	err = tx.QueryRow(ctx, `select project_id::text from project_briefs where digest=$1 or extract_digest=$2 order by revision desc limit 1`, ident.digest, ident.extract).Scan(&known)
	if err == nil && known != p.ID {
		return "", engine.ErrConflict
	}
	if errors.Is(err, pgx.ErrNoRows) {
		data, x := json.Marshal(brief)
		if x != nil {
			return "", x
		}
		_, err = tx.Exec(ctx, `insert into project_briefs(tenant_id,project_id,revision,digest,extract_digest,signature,content,created_by) values(app_tenant(),$1,$2,$3,$4,$5,$6,app_member())`, p.ID, plan.Revision+1, ident.digest, ident.extract, ident.signature, data)
	}
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `insert into discovery_transfers(request_id,project_id,version,mapping) values($1,$2,$3,$4)`, req.ID, p.ID, link.Version, in.Mapping)
	return p.Key, err
}
