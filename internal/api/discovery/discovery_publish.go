package discovery

import (
	"encoding/json"
	"errors"
	"maps"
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
		link, visible, err := s.publicationLink(tx, e, item)
		if err != nil {
			return nil, err
		}
		if !visible {
			continue
		}
		out = append(out, link)
	}
	return out, nil
}

// publicationLink descrive la richiesta pubblicata da un elemento; visible è falso se chi legge non può vederla.
func (s *Server) publicationLink(tx pgx.Tx, e *discoveryEnv, item dsc.Publication) (link discoveryLink, visible bool, err error) {
	link = discoveryLink{ID: item.ID, Version: item.Version, Locked: true}
	req, err := s.Engine.Get(e.ctx, tx, e.actor, item.Request)
	if errors.Is(err, engine.ErrForbidden) || errors.Is(err, engine.ErrNotFound) {
		return link, false, nil
	}
	if err != nil {
		return link, false, err
	}
	link.Demand = req.Key
	link.Confidential = req.Confidential
	link.State = req.State
	link.Changed = item.Fingerprint != requestPrint(req, item.Fields)
	link.Decisions, err = dsc.RequestDecisions(e.ctx, tx, req.ID)
	if err != nil {
		return link, false, err
	}
	if len(link.Decisions) > 0 {
		link.Decision = link.Decisions[0].Decision
	}
	pid, err := dsc.ProjectIDOfRequest(e.ctx, tx, req.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return link, false, err
	}
	if err = s.linkProjectState(tx, e, req, pid, &link); err != nil {
		return link, false, err
	}
	return link, true, nil
}

// linkProjectState completa il collegamento con il progetto nato dalla richiesta, o con la possibilità di crearlo.
func (s *Server) linkProjectState(tx pgx.Tx, e *discoveryEnv, req *engine.Element, pid string, link *discoveryLink) (err error) {
	if pid == "" {
		if !e.off["projects"] && e.actor.Has("projects.plan") && link.Decision == "" {
			_, link.CanProject, err = s.Projects.ProjectOfRequest(e.ctx, tx, e.actor, req.ID)
			if err != nil {
				return err
			}
		}
		link.Locked = req.StateCategory == "cancelled" || req.StateCategory == "done" || link.Changed || !slices.Contains([]string{"", "deferred", "cancelled"}, link.Decision) || s.Engine.CheckEditable(e.ctx, tx, req) != nil
	} else if !e.off["projects"] {
		p, x := s.Engine.Get(e.ctx, tx, e.actor, pid)
		if x == nil {
			link.Project = p.Key
			if link.Transferred, err = dsc.TransferExists(e.ctx, tx, req.ID, pid); err != nil {
				return err
			}
		} else if !errors.Is(x, engine.ErrForbidden) && !errors.Is(x, engine.ErrNotFound) {
			return x
		}
	}
	return nil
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
	ids := slices.Clone(in.Selected)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	keys := []string{}
	for _, id := range ids {
		key, err := s.publishCandidate(tx, e, h, in, id)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// publishCandidate pubblica una proposta confermata come richiesta nuova o come aggiornamento di quella già pubblicata e ne restituisce la chiave.
func (s *Server) publishCandidate(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, id string) (string, error) {
	ctx := e.ctx
	item, err := candidate(tx, e, h, id, 0)
	if err != nil {
		return "", err
	}
	if item.Version, err = confirmCandidate(tx, e, h, in, item); err != nil {
		return "", err
	}
	if !dsc.Valid(item.Content.Publication(), 18000) {
		return "", engine.InvalidValue("text", "Riduci il testo della proposta.")
	}
	prev, err := dsc.LastPublication(ctx, tx, h.ID, id)
	var req *engine.Element
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		req, err = s.createPublishedRequest(tx, e, in, item.Content)
		if err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	default:
		var unchanged bool
		req, unchanged, err = s.updatePublishedRequest(tx, e, prev, item)
		if err != nil {
			return "", err
		}
		if unchanged {
			return req.Key, s.proposeReach(tx, e, h, in, item.Content.Apps, req.ID)
		}
	}
	if err = recordPublication(tx, e, h.ID, id, item.Version, req, item.Content); err != nil {
		return "", err
	}
	if err = s.Demand.AddQuestions(ctx, tx, e.actor, req, questionsToAsk(item.Content)); err != nil {
		return "", err
	}
	if err = s.keepApps(tx, e, req.ID, item.Content.Apps); err != nil {
		return "", err
	}
	return req.Key, s.proposeReach(tx, e, h, in, item.Content.Apps, req.ID)
}

// requestPrint è l'impronta di ciò che la pubblicazione ha scritto: titolo, descrizione e campi. Se cambia, qualcuno ha
// corretto la richiesta a mano.
func requestPrint(req *engine.Element, fields []string) string {
	text := req.Title + "\n" + req.BodyText
	for _, k := range fields {
		v, _ := req.Fields[k].(string)
		text += "\n" + k + "=" + v
	}
	return dsc.Hash(text)
}

func recordPublication(tx pgx.Tx, e *discoveryEnv, discovery, candidate string, version int, req *engine.Element, c dsc.Proposal) error {
	keys := make([]string, len(c.Fields))
	for i, f := range c.Fields {
		keys[i] = f.Key
	}
	slices.Sort(keys)
	return dsc.InsertPublication(e.ctx, tx, discovery, candidate, req.Version,
		dsc.Publication{Version: version, Request: req.ID, Fingerprint: requestPrint(req, keys), Fields: keys})
}

// requestFields sono i campi della proposta come li scrive il motore; uno rimasto senza testo si svuota.
func requestFields(c dsc.Proposal) demand.FieldValues {
	out := demand.FieldValues{}
	for _, f := range c.Fields {
		if text := f.Full(); text != "" {
			out[f.Key] = text
		} else {
			out[f.Key] = nil
		}
	}
	return out
}

func questionsToAsk(c dsc.Proposal) []demand.NewQuestion {
	out := make([]demand.NewQuestion, len(c.Questions))
	for i, q := range c.Questions {
		out[i] = demand.NewQuestion{Question: q.Question, Who: q.Who}
	}
	return out
}

// confirmCandidate segna come riletta la versione che si sta mandando e ne restituisce il numero. Vale solo per la
// versione che la persona aveva davanti: se nel frattempo il testo è cambiato, va riletto.
func confirmCandidate(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, item dsc.Record) (int, error) {
	if in.Version != 0 && in.Version != item.Version {
		return 0, engine.ErrConflict
	}
	if item.Content.Confirmed {
		return item.Version, nil
	}
	if in.Version == 0 || len(in.Selected) != 1 {
		return 0, engine.ErrConflict
	}
	item.Content.Confirmed = true
	return item.Version + 1, dsc.InsertNote(e.ctx, tx, h.ID, item.ID, item.Version+1, "candidate", item.Content)
}

// createPublishedRequest crea la richiesta di una proposta mai pubblicata, con i dati scritti nel modulo; riservata se chi manda lo chiede.
func (s *Server) createPublishedRequest(tx pgx.Tx, e *discoveryEnv, in discoveryRequest, c dsc.Proposal) (*engine.Element, error) {
	ctx := e.ctx
	draft := demand.NewRequest{Title: strings.TrimSpace(c.Title), Description: c.Publication(), SponsorID: in.Sponsor, Data: in.Request.Data, Fields: demand.FieldValues{}}
	// Ciò che la persona ha scritto nel modulo vale più di ciò che viene dal documento.
	maps.Copy(draft.Fields, requestFields(c))
	maps.Copy(draft.Fields, in.Request.Fields)
	draft.RequestingUnitID = nil
	if in.Unit != "" {
		if !engine.IsUUID(in.Unit) {
			return nil, engine.ErrNotFound
		}
		draft.RequestingUnitID = &in.Unit
	}
	if in.Sponsor != "" {
		if err := e.member(tx, in.Sponsor); err != nil {
			return nil, err
		}
	}
	req, err := s.Demand.Create(ctx, tx, e.actor, draft)
	if err != nil {
		return nil, err
	}
	if in.Private {
		if _, err = s.Engine.SetConfidential(ctx, tx, e.actor, req.ID, true, nil, nil); err != nil {
			return nil, err
		}
	}
	return req, nil
}

// updatePublishedRequest aggiorna la richiesta già pubblicata, se nessuno l'ha cambiata a mano; unchanged dice che la versione era già quella.
func (s *Server) updatePublishedRequest(tx pgx.Tx, e *discoveryEnv, prev dsc.Publication, item dsc.Record) (req *engine.Element, unchanged bool, err error) {
	ctx := e.ctx
	if err = dsc.LockElement(ctx, tx, prev.Request); err != nil {
		return nil, false, err
	}
	req, err = s.Engine.Get(ctx, tx, e.actor, prev.Request)
	if err != nil {
		return nil, false, err
	}
	if item.Version == prev.Version {
		return req, true, nil
	}
	blocked, err := dsc.RequestBlocked(ctx, tx, req.ID)
	if err != nil {
		return nil, false, err
	}
	if blocked || req.StateCategory == "cancelled" || req.StateCategory == "done" || prev.Fingerprint != requestPrint(req, prev.Fields) {
		return nil, false, engine.ErrConflict
	}
	title, text := strings.TrimSpace(item.Content.Title), item.Content.Publication()
	req, err = s.Engine.Update(ctx, tx, e.actor, req.ID, engine.UpdateInput{Version: req.Version, Title: &title, BodyText: &text, Fields: requestFields(item.Content), Manual: true})
	return req, false, err
}

func (s *Server) discoveryDestination(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (*engine.Element, dsc.Proposal, discoveryLink, error) {
	var empty dsc.Proposal
	var link discoveryLink
	if !publishesDiscovery(h.Access) || e.off["demand"] || e.off["projects"] || !e.actor.Has("projects.plan") {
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
		return s.projectFromDiscovery(tx, e, in, req, link)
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
	if err = s.createTransferWorkPackages(tx, e, in, p, plan); err != nil {
		return "", err
	}
	brief := transferBrief(plan.Content, req)
	if err = s.storeTransferBrief(tx, e, p, plan.Revision, &brief); err != nil {
		return "", err
	}
	err = dsc.InsertTransfer(ctx, tx, req.ID, p.ID, link.Version, in.Mapping)
	return p.Key, err
}

// projectFromDiscovery crea il progetto dalla richiesta, oppure restituisce quello che esiste già.
func (s *Server) projectFromDiscovery(tx pgx.Tx, e *discoveryEnv, in discoveryRequest, req *engine.Element, link discoveryLink) (string, error) {
	ctx := e.ctx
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

// createTransferWorkPackages crea i pacchetti di lavoro scelti come «nuovi» e controlla che gli altri esistano già; scrive le chiavi create nella mappa delle scelte.
func (s *Server) createTransferWorkPackages(tx pgx.Tx, e *discoveryEnv, in discoveryRequest, p *engine.Element, plan transferPlan) error {
	ctx := e.ctx
	for _, task := range plan.Content.Tasks {
		choice := in.Mapping[task.Title]
		if choice == "skip" {
			continue
		}
		var app *string
		if task.App != "" {
			if e.off["architecture"] {
				return engine.ErrForbidden
			}
			a, x := s.Engine.Get(ctx, tx, e.actor, task.App)
			if x != nil {
				return x
			}
			if a.TypeKey != "application" {
				return engine.ErrNotFound
			}
			app = &a.ID
		}
		if choice != "create" {
			if !slices.ContainsFunc(plan.Existing, func(v transferWP) bool { return v.Key == choice && (task.App == "" || task.App == v.Application) }) {
				return engine.ErrConflict
			}
			continue
		}
		if slices.ContainsFunc(plan.Existing, func(v transferWP) bool {
			return strings.EqualFold(strings.TrimSpace(task.Title), strings.TrimSpace(v.Title)) || task.App != "" && task.App == v.Application
		}) {
			return engine.ErrConflict
		}
		w := projects.ItemInput{Kind: projects.TypeWorkPackage, Title: task.Title, ApplicationID: app, Start: task.Start, End: task.End}
		if task.Days > 0 {
			w.EffortDays = &task.Days
		}
		created, x := s.Projects.CreateItem(ctx, tx, e.actor, p.ID, w)
		if x != nil {
			return x
		}
		in.Mapping[task.Title] = created.Key
	}
	return nil
}

// transferBrief costruisce la scheda del progetto con i requisiti della proposta trasferita.
func transferBrief(c dsc.Proposal, req *engine.Element) projectshttp.ProjectBrief {
	brief := projectshttp.ProjectBrief{Title: c.Title, Summary: c.Body, Kind: "br", Origin: req.Key, Verifier: "role:business_owner", Sources: []projectshttp.BriefSource{{ID: 1, Text: c.Brief()}}, Requirements: []projectshttp.BriefRow{}, Systems: []projectshttp.BriefRow{}, Questions: []projectshttp.BriefRow{}}
	for _, text := range c.Requirements {
		brief.Requirements = append(brief.Requirements, projectshttp.BriefRow{Ref: 1, Text: text, Test: c.Criteria, Create: true})
	}
	return brief
}

// storeTransferBrief applica le righe della scheda al progetto e la registra, a meno che appartenga già a un altro progetto.
func (s *Server) storeTransferBrief(tx pgx.Tx, e *discoveryEnv, p *engine.Element, revision int, brief *projectshttp.ProjectBrief) error {
	ctx := e.ctx
	if err := (&projectshttp.Server{State: s.State}).ApplyBriefRows(ctx, tx, e.actor, p, brief); err != nil {
		return err
	}
	ident := projectshttp.FingerprintBrief(brief.Sources, "")
	if ident.Signature == nil {
		ident.Signature = []int64{}
	}
	known, err := dsc.BriefOwner(ctx, tx, ident.Digest, ident.Extract)
	if err == nil && known != p.ID {
		return engine.ErrConflict
	}
	if errors.Is(err, pgx.ErrNoRows) {
		data, x := json.Marshal(*brief)
		if x != nil {
			return x
		}
		err = dsc.InsertBrief(ctx, tx, p.ID, revision+1, ident.Digest, ident.Extract, ident.Signature, data)
	}
	return err
}
