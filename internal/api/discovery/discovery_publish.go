package discovery

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	projectshttp "regia/internal/api/projects"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	dsc "regia/internal/modules/discovery"
	"regia/internal/modules/projects"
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

type discoveryDecision = dsc.LinkDecision

func (s *Server) discoveryLinks(tx pgx.Tx, e *discoveryEnv, id string) ([]discoveryLink, error) {
	out := []discoveryLink{}
	if e.off["demand"] {
		return out, nil
	}
	items, err := dsc.LatestPublications(e.ctx, tx, id)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		link := discoveryLink{ID: item.ID, Version: item.Version, Locked: true}
		req, err := s.Engine.Get(e.ctx, tx, e.actor, item.Request)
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
		link.Decisions, err = dsc.RequestDecisions(e.ctx, tx, req.ID)
		if err != nil {
			return nil, err
		}
		if len(link.Decisions) > 0 {
			link.Decision = link.Decisions[0].Decision
		}
		pid, err := dsc.ProjectIDOfRequest(e.ctx, tx, req.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if pid == "" {
			if !e.off["projects"] && e.actor.Has("projects.plan") && link.Decision == "" {
				_, link.CanProject, err = s.Projects.ProjectOfRequest(e.ctx, tx, e.actor, req.ID)
				if err != nil {
					return nil, err
				}
			}
			link.Locked = req.StateCategory == "cancelled" || req.StateCategory == "done" || link.Changed || !slices.Contains([]string{"", "deferred", "cancelled"}, link.Decision) || s.Engine.CheckEditable(e.ctx, tx, req) != nil
		} else if !e.off["projects"] {
			p, x := s.Engine.Get(e.ctx, tx, e.actor, pid)
			if x == nil {
				link.Project = p.Key
				if link.Transferred, err = dsc.TransferExists(e.ctx, tx, req.ID, pid); err != nil {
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
	return dsc.CandidateRecord(e.ctx, tx, h.ID, id, version)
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
		prev, err := dsc.LastPublication(ctx, tx, h.ID, id)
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
			req, err = s.Demand.Create(ctx, tx, e.actor, draft)
			if err != nil {
				return nil, err
			}
			if in.Private {
				if _, err = s.Engine.SetConfidential(ctx, tx, e.actor, req.ID, true, nil, nil); err != nil {
					return nil, err
				}
			}
		case err != nil:
			return nil, err
		default:
			if err = dsc.LockElement(ctx, tx, prev.Request); err != nil {
				return nil, err
			}
			req, err = s.Engine.Get(ctx, tx, e.actor, prev.Request)
			if err != nil {
				return nil, err
			}
			if item.Version == prev.Version {
				keys = append(keys, req.Key)
				continue
			}
			blocked, err := dsc.RequestBlocked(ctx, tx, req.ID)
			if err != nil {
				return nil, err
			}
			if blocked || req.StateCategory == "cancelled" || req.StateCategory == "done" || prev.Fingerprint != dsc.Hash(req.Title+"\n"+req.BodyText) {
				return nil, engine.ErrConflict
			}
			req, err = s.Engine.Update(ctx, tx, e.actor, req.ID, engine.UpdateInput{Version: req.Version, Title: &title, BodyText: &text, Manual: true})
			if err != nil {
				return nil, err
			}
		}
		if err = dsc.InsertPublication(ctx, tx, h.ID, id, item.Version, req.ID, req.Version, dsc.Hash(req.Title+"\n"+req.BodyText)); err != nil {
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
	req, err := s.Engine.Get(e.ctx, tx, e.actor, link.Demand)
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
	plan, err := s.Projects.GetPlan(e.ctx, tx, e.actor, l.Project)
	if err != nil {
		return out, err
	}
	if !plan.CanEdit || plan.Baseline != nil {
		return out, engine.ErrForbidden
	}
	project, err := s.Engine.Get(e.ctx, tx, e.actor, l.Project)
	if err != nil {
		return out, err
	}
	if err := projects.CheckTransferScope(e.ctx, tx, req.ID, project.ID); err != nil {
		return out, err
	}
	if project.StateCategory == "done" || project.StateCategory == "cancelled" {
		return out, engine.ErrConflict
	}
	if ok, x := s.Projects.CanSetManager(e.ctx, tx, e.actor, project); x != nil || !ok {
		return out, engine.ErrForbidden
	}
	out.Project = l.Project
	out.Content = content
	out.Existing = []transferWP{}
	out.Revision, _, err = projectshttp.CurrentBrief(e.ctx, tx, project.ID)
	if err != nil {
		return out, err
	}
	for _, i := range plan.Items {
		if i.Kind != projects.TypeWorkPackage {
			continue
		}
		wp := transferWP{Key: i.Key, Title: i.Title}
		if i.ApplicationID != nil {
			app, x := s.Engine.Get(e.ctx, tx, e.actor, *i.ApplicationID)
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
		p, _, x := s.Projects.FromRequest(ctx, tx, e.actor, req.ID, strings.TrimSpace(in.Project))
		if x != nil {
			return "", x
		}
		if _, x = s.Engine.Get(ctx, tx, e.actor, p.ID); x != nil {
			return "", x
		}
		return p.Key, nil
	}
	if link.Project == "" || in.Project != link.Project {
		return "", engine.ErrConflict
	}
	if err = dsc.LockProjectBriefs(ctx, tx); err != nil {
		return "", err
	}
	p, err := s.Engine.Get(ctx, tx, e.actor, link.Project)
	if err != nil {
		return "", err
	}
	if err = dsc.LockElements(ctx, tx, req.ID, p.ID); err != nil {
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
			a, x := s.Engine.Get(ctx, tx, e.actor, task.App)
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
		created, x := s.Projects.CreateItem(ctx, tx, e.actor, p.ID, w)
		if x != nil {
			return "", x
		}
		in.Mapping[task.Title] = created.Key
	}
	brief := projectshttp.ProjectBrief{Title: c.Title, Summary: c.Body, Kind: "br", Origin: req.Key, Verifier: "role:business_owner", Sources: []projectshttp.BriefSource{{ID: 1, Text: c.Publication()}}, Requirements: []projectshttp.BriefRow{}, Systems: []projectshttp.BriefRow{}, Questions: []projectshttp.BriefRow{}}
	for _, text := range c.Requirements {
		brief.Requirements = append(brief.Requirements, projectshttp.BriefRow{Ref: 1, Text: text, Test: c.Criteria, Create: true})
	}
	if err = (&projectshttp.Server{State: s.State}).ApplyBriefRows(ctx, tx, e.actor, p, &brief); err != nil {
		return "", err
	}
	ident := projectshttp.FingerprintBrief(brief.Sources, "")
	if ident.Signature == nil {
		ident.Signature = []int64{}
	}
	known, err := dsc.BriefOwner(ctx, tx, ident.Digest, ident.Extract)
	if err == nil && known != p.ID {
		return "", engine.ErrConflict
	}
	if errors.Is(err, pgx.ErrNoRows) {
		data, x := json.Marshal(brief)
		if x != nil {
			return "", x
		}
		err = dsc.InsertBrief(ctx, tx, p.ID, plan.Revision+1, ident.Digest, ident.Extract, ident.Signature, data)
	}
	if err != nil {
		return "", err
	}
	err = dsc.InsertTransfer(ctx, tx, req.ID, p.ID, link.Version, in.Mapping)
	return p.Key, err
}
