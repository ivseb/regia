package plan

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/platform/i18n"
)

// Legami del progetto con la richiesta da cui nasce e con i suoi work package. Se sono accesi e in
// quali fasi scattano lo decide l'organizzazione (engine/core/element_links.go); senza una scelta
// valgono le fasi che si riconoscono dal significato, così un processo rinominato continua a funzionare.
const (
	LinkRequestCreates  = core.LinkRequestCreates
	LinkStartedMoves    = "project_started_moves_request"
	LinkClosedMoves     = "project_closed_moves_request"
	LinkCreatesPackages = "project_creates_work_packages"
	LinkWaitsPackages   = "project_waits_work_packages"
)

func init() {
	i18n.Register(map[string]i18n.Msg{
		"projects.wait_packages.name": {It: "Work package da finire", En: "Work packages to finish"},
		"projects.wait_packages.one": {
			It: "Un work package non è ancora in «{phase}»: finiscilo o annullalo, poi il progetto può andare avanti.",
			En: "One work package is not in “{phase}” yet: finish it or cancel it, then the project can move on.",
		},
		"projects.wait_packages.many": {
			It: "{n} work package non sono ancora in «{phase}»: finiscili o annullali, poi il progetto può andare avanti.",
			En: "{n} work packages are not in “{phase}” yet: finish them or cancel them, then the project can move on.",
		},
		"projects.wait_packages.open": {It: "Apri il piano", En: "Open the plan"},
	})
}

// RegisterLinks mette nel catalogo del motore i legami che questo modulo esegue.
func RegisterLinks(eng *engine.Service) {
	eng.Link(engine.ElementLink{Key: LinkRequestCreates, Kind: engine.LinkCreate, From: core.RequestType, To: core.TypeProject,
		Default: true, FromMeaning: engine.MeaningApproved})
	eng.Link(engine.ElementLink{Key: LinkStartedMoves, Kind: engine.LinkMove, From: core.TypeProject, To: core.RequestType,
		Default: true, FromMeaning: engine.MeaningExecution, ToMeaning: engine.MeaningExecution})
	eng.Link(engine.ElementLink{Key: LinkClosedMoves, Kind: engine.LinkMove, From: core.TypeProject, To: core.RequestType,
		Default: true, FromMeaning: "done", ToMeaning: "done"})
	eng.Link(engine.ElementLink{Key: LinkCreatesPackages, Kind: engine.LinkCreate, From: core.TypeProject, To: core.TypeWorkPackage, Fixed: true})
	eng.Link(engine.ElementLink{Key: LinkWaitsPackages, Kind: engine.LinkWait, From: core.TypeProject, To: core.TypeWorkPackage,
		FromMeaning: "done", ToMeaning: "done"})
}

// RequestMoved: la richiesta approvata diventa direttamente il progetto. Se è stata scelta una fase,
// il progetto nasce da lì in poi, ma mai da una richiesta non ancora approvata.
func (s *Service) RequestMoved(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ok, err := core.Installed(ctx, tx); err != nil || !ok {
		return err
	}
	link, err := s.Eng.LinkOf(ctx, tx, LinkRequestCreates)
	if err != nil || !link.Enabled {
		return err
	}
	if has, err := changesql.New(tx).HasProject(ctx, ev.Element.ID); err != nil || has {
		return err
	}
	if link.FromPhase != "" {
		states, _, err := s.Eng.Phases(ctx, tx, ev.Element)
		if err != nil {
			return err
		}
		at := engine.PathIndex(states, link.FromPhase)
		// Un processo senza quella fase torna al solo criterio dell'approvazione.
		if at >= 0 && engine.PathIndex(states, ev.Element.State) < at {
			return nil
		}
	}
	ok, err := RequestApproved(ctx, tx, ev.Element)
	if err != nil || !ok {
		return err
	}
	_, _, err = s.FromRequestElement(ctx, tx, core.SysActor(ev.Actor), ev.Element, "")
	return err
}

// ProjectMoved allinea le richieste del progetto quando il progetto va in esecuzione o si chiude.
// Se il processo della richiesta non consente il passaggio, la richiesta resta dov'è e la Panoramica
// lo segnala.
func (s *Service) ProjectMoved(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.System {
		return nil
	}
	for _, key := range []string{LinkStartedMoves, LinkClosedMoves} {
		link, err := s.Eng.LinkOf(ctx, tx, key)
		if err != nil {
			return err
		}
		if !link.Enabled {
			continue
		}
		hit, err := s.projectReached(ctx, tx, ev, link)
		if err != nil {
			return err
		}
		if !hit {
			continue
		}
		ids, err := projectsql.New(tx).RequestIDs(ctx, ev.Element.ID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := s.alignRequest(ctx, tx, ev, link, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// projectReached dice se il passaggio appena fatto è quello che fa scattare il legame.
func (s *Service) projectReached(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent, link engine.LinkSetting) (bool, error) {
	el := ev.Element
	if link.FromPhase != "" {
		return strings.EqualFold(el.State, link.FromPhase), nil
	}
	if link.Key == LinkClosedMoves {
		return el.StateCategory == "done", nil
	}
	if el.StateCategory != "in_progress" {
		return false, nil
	}
	off, err := s.offPath(ctx, tx, el.ID)
	return !off, err
}

// alignRequest porta la richiesta nella fase del legame, solo in avanti e mai se è già finita.
func (s *Service) alignRequest(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent, link engine.LinkSetting, id string) error {
	req, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, id)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if req.StateID == nil || req.StateCategory == "done" || req.StateCategory == "cancelled" {
		return nil
	}
	if link.Key == LinkClosedMoves {
		// La richiesta si chiude con l'ultimo dei suoi progetti.
		if busy, err := projectsql.New(tx).HasOpenProjects(ctx, req.ID); err != nil || busy {
			return err
		}
	}
	states, _, err := s.Eng.Phases(ctx, tx, req)
	if err != nil {
		return err
	}
	target := followTarget(states, *req.StateID, link)
	if target == "" || strings.EqualFold(target, req.State) {
		return nil
	}
	moved, err := s.Eng.Follow(ctx, tx, ev.Actor, req.ID, target)
	if err != nil || !moved {
		return err
	}
	return engine.AddActivity(ctx, tx, req.ID, ev.Actor.MemberID, "project", "aligned", AlignmentEvent{Project: ev.Element.Key, To: target}, nil)
}

// followTarget è la fase in cui il legame porta la richiesta; vuota se non deve muoversi.
func followTarget(states []engine.State, stateID string, link engine.LinkSetting) string {
	exec, execAt, cur := execState(states, stateID)
	if cur < 0 {
		return "" // fuori percorso (sospesa): decide chi l'ha sospesa
	}
	if link.ToPhase != "" {
		if at := engine.PathIndex(states, link.ToPhase); at > cur {
			return link.ToPhase
		}
		return ""
	}
	if link.Key == LinkClosedMoves {
		return firstDone(states)
	}
	if execAt >= 0 && cur < execAt {
		return exec.Name
	}
	return ""
}

// WaitsPackages ferma il progetto finché i suoi work package non sono arrivati alla fase del legame.
// Un work package annullato non si aspetta.
func (s *Service) WaitsPackages(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
	if el.TypeKey != core.TypeProject || step.To.Category == "cancelled" {
		return nil, nil
	}
	link, err := s.Eng.LinkOf(ctx, tx, LinkWaitsPackages)
	if err != nil || !link.Enabled {
		return nil, err
	}
	states, _, err := s.Eng.Phases(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	// Dalla fase scelta in poi, così non la si aggira saltandola.
	at, to := engine.PathIndex(states, link.FromPhase), engine.PathIndex(states, step.To.Name)
	if at >= 0 && to < at || at < 0 && step.To.Category != "done" {
		return nil, nil
	}
	wp, err := engine.LoadType(ctx, tx, core.TypeWorkPackage)
	if err != nil {
		return nil, err
	}
	need := engine.PathIndex(wp.States, link.ToPhase)
	phase := link.ToPhase
	if need < 0 {
		phase = firstDone(wp.States)
	}
	rows, err := projectsql.New(tx).PackageStates(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	open := 0
	for _, r := range rows {
		if r.Category == "done" || r.Category == "cancelled" || need >= 0 && engine.PathIndex(wp.States, r.State) >= need {
			continue
		}
		open++
	}
	if open == 0 {
		return nil, nil
	}
	lang, msg := i18n.Lang(ctx), "projects.wait_packages.many"
	if open == 1 {
		msg = "projects.wait_packages.one"
	}
	return []engine.TransitionWarning{{Key: "wait_packages", Name: i18n.T(lang, "projects.wait_packages.name"),
		Message: i18n.T(lang, msg, i18n.P{"n": open, "phase": phase}),
		Remedy:  &engine.Remedy{Kind: "link", Target: "/projects/" + el.Key + "/plan", Label: i18n.T(lang, "projects.wait_packages.open")},
		Block:   true}}, nil
}
