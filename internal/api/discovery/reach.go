package discovery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	pgx "github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"

	dai "regia/internal/ai/discovery"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
)

const (
	maxReachStarts = 5
	// reachAtOnce: quante applicazioni si guardano insieme. Di più, un modello di casa le mette in fila comunque.
	reachAtOnce = 3
	// reachRepos: un'applicazione può stare in più repository; i primi due bastano a capire se va toccata.
	reachRepos = 2
	// reachMemory è quanto codice si tiene in memoria tutto insieme; oltre, un'applicazione si rilegge al suo turno.
	reachMemory = 192 << 20
)

var (
	errReachStart = engine.InvalidCode("validation.discovery.reach_start", "start", "Scegli da una a cinque applicazioni da cui parte il lavoro.")
	errReachCode  = engine.InvalidCode("validation.discovery.reach_code", "start", "Di queste applicazioni Regia non può leggere il codice.")
)

// reachFrom calcola dove arriva un lavoro che parte dalle applicazioni indicate, senza AI.
func (s *Server) reachFrom(tx pgx.Tx, e *discoveryEnv, starts []string, targets github.Targets) (*dsc.Reach, *architecture.Reach, error) {
	if e.off["architecture"] || !e.actor.Has("element.read") {
		return nil, nil, engine.ErrForbidden
	}
	found, err := s.Architecture.Reach(e.ctx, tx, e.actor, starts)
	if err != nil {
		return nil, nil, err
	}
	out := &dsc.Reach{Apps: []dsc.ReachApp{}, Links: []dsc.ReachLink{}, Decide: []string{}, Hidden: found.Hidden, More: found.More}
	for _, n := range found.Nodes {
		a := dsc.ReachApp{ID: n.ID, Key: n.Key, Name: n.Name, Type: n.Type, Level: n.Level, From: n.From, Via: n.Via, Needed: n.Needed, Code: len(codeOf(targets, n.Key)) > 0}
		if n.Team != nil {
			a.Team = *n.Team
		}
		out.Apps = append(out.Apps, a)
	}
	return out, found, nil
}

// codeOf sono i repository con il codice di un'applicazione del catalogo.
func codeOf(targets github.Targets, key string) (out []github.SourceTarget) {
	for _, t := range targets {
		if key != "" && t.Ref == key && t.Role.Application() {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b github.SourceTarget) int { return cmp.Compare(a.Name, b.Name) })
	return out[:min(len(out), reachRepos)]
}

// previewReach mostra quali applicazioni si guarderanno, prima di spendere qualcosa.
func (s *Server) previewReach(tx pgx.Tx, e *discoveryEnv, starts []string) (*reachResponse, error) {
	ids, err := s.startApps(tx, e, starts)
	if err != nil {
		return nil, err
	}
	_, targets, err := s.readableCode(tx, e)
	if err != nil {
		return nil, err
	}
	out, _, err := s.reachFrom(tx, e, ids, targets)
	if errors.Is(err, architecture.ErrReachStart) {
		err = errReachStart
	}
	return out, err
}

// startApps riconosce le applicazioni di partenza, per identificativo o per chiave.
func (s *Server) startApps(tx pgx.Tx, e *discoveryEnv, refs []string) ([]string, error) {
	if len(refs) == 0 || len(refs) > maxReachStarts {
		return nil, errReachStart
	}
	ids := make([]string, len(refs))
	for i, ref := range refs {
		app, err := s.Engine.Get(e.ctx, tx, e.actor, ref)
		if err != nil {
			return nil, err
		}
		ids[i] = app.ID
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// checkReach controlla da dove si parte e che ci sia del codice da guardare: senza, l'elenco che si vede già basta.
func (s *Server) checkReach(tx pgx.Tx, e *discoveryEnv, l *dsc.Lookup, targets github.Targets) (err error) {
	if l.Start, err = s.startApps(tx, e, l.Start); err != nil {
		return err
	}
	reach, _, err := s.reachFrom(tx, e, l.Start, targets)
	switch {
	case errors.Is(err, architecture.ErrReachStart):
		return errReachStart
	case err != nil:
		return err
	case !slices.ContainsFunc(reach.Apps, func(a dsc.ReachApp) bool { return a.Code }):
		return errReachCode
	}
	return nil
}

// prepareReach ricalcola la strada con i permessi di chi ha chiesto e riprende ciò che si era già visto prima di
// un'interruzione.
func (r *lookupRun) prepareReach(tx pgx.Tx, targets github.Targets) error {
	reach, found, err := r.s.reachFrom(tx, r.e, r.lookup.Start, targets)
	if err != nil {
		return err
	}
	if seen := r.lookup.Result.Reach; seen != nil {
		for i := range reach.Apps {
			a := &reach.Apps[i]
			if old := seen.App(a.ID); old != nil && old.Verdict != "" && a.Code {
				a.Verdict, a.Note, a.Answer, a.Evidence = old.Verdict, old.Note, old.Answer, old.Evidence
			}
		}
		reach.Links = seen.Links
	}
	r.lookup.Result = dsc.LookupResult{Evidence: []dsc.LookupProof{}, Unsure: []string{}, Reach: reach}
	r.links, r.repos = found.Links, map[string][]github.SourceTarget{}
	for i := range reach.Apps {
		a := &reach.Apps[i]
		if !a.Code {
			a.Verdict = dsc.ReachUnread
			continue
		}
		r.repos[a.ID] = codeOf(targets, a.Key)
		r.targets = append(r.targets, r.repos[a.ID]...)
	}
	return r.findBeyond(tx, targets)
}

// reachCode è il codice di un'applicazione: names resta anche quando i testi, troppo grandi, si rileggono al turno.
type reachCode struct {
	repos []dai.Repo
	webs  []string
	names dai.Names
}

// follow guarda le applicazioni una per una, poi tira le somme.
func (r *lookupRun) follow() error {
	apps := r.lookup.Result.Reach.Apps
	code := make([]reachCode, len(apps))
	names := make([]dai.Names, len(apps))
	size := 0
	for i := range apps {
		if apps[i].Verdict == dsc.ReachUnread {
			continue
		}
		r.progress(apps[i].Name)
		c, n, err := r.readCode(apps[i])
		if errors.Is(err, github.ErrRepoNotFound) {
			apps[i].Verdict = dsc.ReachUnread
			continue
		}
		if err != nil {
			return err
		}
		names[i] = c.names
		if size += n; size > reachMemory {
			c.repos = nil
		}
		code[i] = c
	}
	shared := dai.SharedNames(names, r.linked)
	if err := r.lookAtAll(code, shared); err != nil {
		return err
	}
	r.lookup.Outcome, r.lookup.Cost = dsc.LookupReach, r.run.Cost
	r.compareBeyond(names)
	sum, err := r.s.discoveryAI().SumUpReach(r.e.ctx, r.run, r.lookup.Question, r.seen(), r.missing())
	if err != nil {
		return err
	}
	r.lookup.Result.Answer, r.lookup.Result.Reach.Decide, r.lookup.Cost = sum.Summary, sum.Decide, r.run.Cost
	return nil
}

func (r *lookupRun) readCode(app dsc.ReachApp) (c reachCode, size int, err error) {
	for _, t := range r.repos[app.ID] {
		snap, err := r.s.GitHub.ReadSnapshot(r.e.ctx, r.due.TenantID, t)
		if err != nil {
			return c, 0, err
		}
		c.repos, c.webs = append(c.repos, dai.Repo{Name: snap.Name, Commit: snap.Commit, Files: snap.Files}), append(c.webs, snap.Web)
		if !slices.ContainsFunc(r.lookup.Targets, func(x dsc.LookupTarget) bool { return x.Name == snap.Name }) {
			r.lookup.Targets = append(r.lookup.Targets, dsc.LookupTarget{Name: snap.Name, Commit: snap.Commit, Partial: snap.Partial})
		}
		for _, text := range snap.Files {
			size += len(text)
		}
	}
	c.names = dai.NamesOf(c.repos)
	return c, size, nil
}

// linked dice se Architettura collega due applicazioni della strada, in un verso o nell'altro.
func (r *lookupRun) linked(i, j int) bool {
	a, b := r.lookup.Result.Reach.Apps[i].ID, r.lookup.Result.Reach.Apps[j].ID
	return slices.ContainsFunc(r.links, func(l architecture.ReachLink) bool {
		return l.Source == a && l.Target == b || l.Source == b && l.Target == a
	})
}

// lookAtAll guarda più applicazioni insieme. Ciò che si è visto si salva man mano: chi aspetta lo legge subito, e dopo
// un'interruzione si riparte da lì. Il primo guasto ferma le altre.
func (r *lookupRun) lookAtAll(code []reachCode, shared [][]string) error {
	group, ctx := errgroup.WithContext(r.e.ctx)
	group.SetLimit(reachAtOnce)
	w := &reachWork{run: r, code: code, shared: shared}
	for i, app := range r.lookup.Result.Reach.Apps {
		if app.Verdict == "" {
			group.Go(func() error { return w.look(ctx, i, app) })
		}
	}
	return group.Wait()
}

// reachWork è il lavoro in corso su più applicazioni. mu protegge l'esito comune; big fa rileggere un repository grande
// alla volta.
type reachWork struct {
	run     *lookupRun
	code    []reachCode
	shared  [][]string
	mu, big sync.Mutex
}

// look guarda un'applicazione. Una risposta inutilizzabile la lascia da chiedere: non butta via il lavoro sulle altre.
func (w *reachWork) look(ctx context.Context, i int, app dsc.ReachApp) error {
	r, c := w.run, w.code[i]
	if c.repos == nil {
		w.big.Lock()
		defer w.big.Unlock()
		var err error
		if c, _, err = r.readCode(app); err != nil {
			return err
		}
	}
	w.mu.Lock()
	in := dai.ReachApp{Name: r.label(app.ID), Links: r.linksOf(app.ID), Names: w.shared[i], Repos: c.repos}
	mine := &dai.Run{TenantID: r.run.TenantID, Actor: r.run.Actor, Lang: r.run.Lang, Room: r.run.Room - r.run.Cost}
	w.mu.Unlock()
	got, err := r.s.discoveryAI().LookAtApp(ctx, mine, r.lookup.Question, in)
	w.mu.Lock()
	defer w.mu.Unlock()
	r.run.Cost += mine.Cost
	r.run.Tokens += mine.Tokens
	if errors.Is(err, dai.ErrAnswer) {
		got, err = dai.AppReach{Verdict: dsc.ReachAsk}, nil
	}
	if err != nil {
		return err
	}
	r.keep(&r.lookup.Result.Reach.Apps[i], c, got)
	r.saveSoFar()
	return nil
}

func (r *lookupRun) keep(app *dsc.ReachApp, c reachCode, got dai.AppReach) {
	app.Verdict, app.Note, app.Answer = got.Verdict, got.Note, got.Answer
	for _, p := range got.Evidence {
		app.Evidence = append(app.Evidence, proofAt(c.repos[p.Repo].Name, c.webs[p.Repo], p))
	}
	for _, l := range got.Links {
		r.lookup.Result.Reach.Links = append(r.lookup.Result.Reach.Links, dsc.ReachLink{App: app.ID, With: l.With, How: l.How})
	}
}

// saveSoFar salva ciò che si è visto e dice a che punto si è. Se non si riesce a scriverlo la ricerca va avanti.
func (r *lookupRun) saveSoFar() {
	err := r.s.discoveryTx(r.e, false, func(tx pgx.Tx) error { return dsc.SaveLookupResult(r.e.ctx, tx, r.due, r.lookup.Result) })
	if ignoreGone(err) != nil {
		r.s.Log.Warn("avanzamento della ricerca sulle applicazioni", "error", err)
	}
}

// label è il nome di un'applicazione con il numero che ha nell'elenco, lo stesso dei nomi in comune.
func (r *lookupRun) label(id string) string {
	apps := r.lookup.Result.Reach.Apps
	i := slices.IndexFunc(apps, func(a dsc.ReachApp) bool { return a.ID == id })
	return fmt.Sprintf("A%d %s", i+1, apps[i].Name)
}

// linksOf scrive i collegamenti di un'applicazione come li ha scritti chi cura Architettura.
func (r *lookupRun) linksOf(id string) (out []string) {
	for _, l := range r.links {
		if l.Source != id && l.Target != id {
			continue
		}
		line := r.label(l.Source) + " " + l.Name + " " + r.label(l.Target)
		keys := make([]string, 0, len(l.Attrs))
		for k := range l.Attrs {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			line += fmt.Sprintf(" · %v", l.Attrs[k])
		}
		out = append(out, line)
	}
	return out
}

// seen è ciò che si è visto in ogni applicazione, per la sintesi.
func (r *lookupRun) seen() []string {
	apps := r.lookup.Result.Reach.Apps
	out := make([]string, len(apps))
	for i, a := range apps {
		out[i] = a.Name + ": " + map[string]string{dsc.ReachChange: "da cambiare", dsc.ReachSame: "resta com'è", dsc.ReachAsk: "da chiedere", dsc.ReachUnread: "codice non letto"}[a.Verdict]
		if a.From != "" {
			out[i] += " (" + r.label(a.From) + " " + a.Via + ")"
		}
		out[i] += ". " + a.Note + " " + a.Answer
	}
	return out
}

// matchLinks riconosce nel catalogo i sistemi visti nel codice e toglie i collegamenti che in Architettura ci sono già.
func (r *lookupRun) matchLinks(tx pgx.Tx) error {
	reach := r.lookup.Result.Reach
	kept, pairs := []dsc.ReachLink{}, map[[2]string]bool{}
	for _, l := range reach.Links {
		id := l.Target
		if id != "" {
			// Trovata confrontando il codice: si sa già qual è.
		} else if i := slices.IndexFunc(reach.Apps, func(a dsc.ReachApp) bool { return a.Key == l.With || sameName(a.Name, l.With) }); i >= 0 {
			id = reach.Apps[i].ID
		} else {
			var err error
			if id, err = r.s.Architecture.Find(r.e.ctx, tx, r.e.actor, l.With); err != nil {
				return err
			}
		}
		l.Target = id
		pair := [2]string{min(l.App, cmp.Or(id, l.With)), max(l.App, cmp.Or(id, l.With))}
		known := slices.ContainsFunc(r.links, func(x architecture.ReachLink) bool {
			return x.Source == l.App && x.Target == id || x.Source == id && x.Target == l.App
		})
		if id == l.App || known || pairs[pair] {
			continue
		}
		pairs[pair] = true
		kept = append(kept, l)
	}
	reach.Links = kept
	return nil
}
