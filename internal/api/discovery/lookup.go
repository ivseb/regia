package discovery

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	dai "regia/internal/ai/discovery"
	"regia/internal/ai/queue"
	guidedhttp "regia/internal/api/guided"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

const (
	lookupTime = 30 * time.Minute
	// maxOpenLookups: domande in attesa insieme nella stessa Discovery.
	maxOpenLookups = 5
	maxLookupRepos = 3
	// lookupTries: dopo due interruzioni del servizio la ricerca si chiude.
	lookupTries = 2
)

// lookupSlot: una sola indagine alla volta, perché tiene in memoria il testo dei repository.
var lookupSlot = make(chan struct{}, 1)

// askLookup mette in coda una domanda al codice, o riprova quella con l'identificativo indicato. La domanda e il
// codice letto vanno al servizio AI: serve il consenso.
func (s *Server) askLookup(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest) (bool, error) {
	if !in.Consent {
		return false, engine.ErrForbidden
	}
	allowed, targets, err := s.readableCode(tx, e)
	if err != nil {
		return false, err
	}
	if len(allowed) == 0 {
		return false, engine.ErrForbidden
	}
	if in.ID != "" {
		if !engine.IsUUID(in.ID) {
			return false, engine.ErrNotFound
		}
		return dsc.RetryLookup(e.ctx, tx, h.ID, in.ID)
	}
	l := in.Lookup
	if l.Kind == dsc.LookupReach {
		l.Repository, l.Production = "", false
		if err := s.checkReach(tx, e, &l, targets); err != nil {
			return false, err
		}
	} else {
		l.Kind, l.Start = dsc.LookupQuestion, []string{}
	}
	l.Question = strings.TrimSpace(l.Question)
	if !dsc.Valid(l.Question, 1000) {
		return false, engine.InvalidValue("question", "Scrivi una domanda di 1.000 caratteri al massimo.")
	}
	if l.Repository != "" && !slices.Contains(allowed, l.Repository) || l.Production && !producedBy(allowed, targets, l.Repository) {
		return false, engine.ErrForbidden
	}
	if l.TopicID != "" {
		if err := checkTopic(tx, e, h.ID, l.TopicID); err != nil {
			return false, err
		}
	}
	open, err := dsc.OpenLookups(e.ctx, tx, h.ID)
	if err != nil {
		return false, err
	}
	if open >= maxOpenLookups {
		return false, engine.InvalidValue("question", "Ci sono già cinque ricerche in corso: aspetta che ne finisca una.")
	}
	in.ID, err = dsc.AskLookup(e.ctx, tx, h.ID, l)
	return err == nil, err
}

// readableCode elenca i repository che la persona può far leggere, secondo il catalogo e i suoi permessi.
func (s *Server) readableCode(tx pgx.Tx, e *discoveryEnv) ([]string, github.Targets, error) {
	if s.GitHub == nil || e.off["devsecops"] {
		return nil, nil, nil
	}
	return github.AllowedSources(e.ctx, tx, !e.off["architecture"], s.Engine, e.actor)
}

func producedBy(allowed []string, targets github.Targets, repo string) bool {
	if repo != "" {
		return targets[repo].ApplicationVersion
	}
	return slices.ContainsFunc(allowed, func(name string) bool { return targets[name].ApplicationVersion })
}

// lookSoon avvia subito le ricerche in coda, senza aspettare il prossimo giro.
func (s *Server) lookSoon(ctx context.Context) {
	go func() {
		if _, err := s.lookDue(context.WithoutCancel(ctx)); err != nil {
			s.Log.Warn("ricerca nel codice delle Discovery", "error", err)
		}
	}()
}

// lookDue fa le ricerche in coda, una alla volta.
func (s *Server) lookDue(ctx context.Context) (int, error) {
	if s.Assistant == nil || s.GitHub == nil {
		return 0, nil
	}
	select {
	case lookupSlot <- struct{}{}:
		defer func() { <-lookupSlot }()
	default:
		return 0, nil
	}
	done := 0
	down := map[string]bool{}
	for ctx.Err() == nil {
		due, err := dsc.DueLookups(ctx, s.DB.Owner)
		if err != nil {
			return done, err
		}
		due = slices.DeleteFunc(due, func(d dsc.DueLookup) bool { return down[d.TenantID] })
		if len(due) == 0 {
			return done, nil
		}
		switch err := s.lookOne(ctx, due[0]); {
		case errors.Is(err, errAiDown):
			down[due[0].TenantID] = true
		case err != nil:
			return done, err
		default:
			done++
		}
	}
	return done, nil
}

// lookupRun è una ricerca in corso a nome di chi l'ha chiesta.
type lookupRun struct {
	s       *Server
	e       *discoveryEnv
	due     dsc.DueLookup
	lookup  dsc.Lookup
	goal    string
	known   string
	targets []github.SourceTarget
	// repos sono, per ogni applicazione da guardare, i repository con il suo codice; links i collegamenti di Architettura.
	repos map[string][]github.SourceTarget
	links []architecture.ReachLink
	// beyond sono le applicazioni fuori strada con cui confrontare i nomi.
	beyond []beyondApp
	run    *dai.Run
}

// lookOne fa una ricerca. Un esito negativo si scrive sulla domanda: l'errore restituito è solo del servizio.
func (s *Server) lookOne(ctx context.Context, d dsc.DueLookup) error {
	ctx, cancel := context.WithTimeout(queue.Background(ctx), lookupTime)
	defer cancel()
	actor, lang, err := s.Assistant.MemberActor(ctx, d.TenantID, d.MemberID)
	if err != nil && !errors.Is(err, ai.ErrForbidden) {
		return err
	}
	r := &lookupRun{s: s, due: d, run: &dai.Run{TenantID: d.TenantID, Actor: actor, Lang: lang}}
	if err == nil {
		r.e = &discoveryEnv{ctx: i18n.WithLang(ctx, lang), actor: actor, p: &auth.Principal{TenantID: d.TenantID, MemberID: d.MemberID, AccountID: actor.AccountID, MemberType: "standard"}}
		err = r.search()
	}
	if err == nil || errors.Is(err, errLookupTaken) {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	if r.run.Tokens > 0 {
		r.e.ctx = ctx
		if err := s.discoveryTx(r.e, false, func(tx pgx.Tx) error {
			return dsc.AddUse(ctx, tx, d.DiscoveryID, "code", r.run.Cost, r.run.Tokens)
		}); ignoreGone(err) != nil {
			return err
		}
	}
	if waitsForAI(err, r.run) {
		if err := dsc.PauseLookup(ctx, s.DB.Owner, d, lookupFailure(err)); err != nil {
			return err
		}
		return errAiDown
	}
	return dsc.FailLookup(ctx, s.DB.Owner, d, lookupFailure(err), r.run.Cost)
}

// lookupFailure è il codice con cui l'interfaccia spiega perché non c'è una risposta.
func lookupFailure(err error) string {
	switch {
	case errors.Is(err, github.ErrDiscoveryQuota):
		return "quota"
	case errors.Is(err, github.ErrRepoNotFound):
		return "repository"
	case errors.Is(err, errNoRepository):
		return "choose"
	case errors.Is(err, architecture.ErrReachStart):
		return "start"
	case errors.Is(err, errNoProduction):
		return "production"
	case ignoreGone(err) == nil || errors.Is(err, ai.ErrForbidden):
		return "access"
	}
	return failureCode(err)
}

var (
	errNoRepository = errors.New("nessun repository scelto per la domanda")
	errNoProduction = errors.New("nessuna versione in produzione conosciuta")
	errLookupTaken  = errors.New("ricerca già presa da un'altra replica")
)

func (r *lookupRun) search() error {
	if err := r.s.discoveryTx(r.e, false, r.prepare); err != nil {
		return err
	}
	defer r.s.keepLease(r.e.ctx, func(ctx context.Context) error { return dsc.KeepLookup(ctx, r.s.DB.Owner, r.due) })()
	look := r.answer
	if r.lookup.Kind == dsc.LookupReach {
		look = r.follow
	}
	if err := look(); err != nil {
		return err
	}
	r.e.ctx = context.WithoutCancel(r.e.ctx)
	return r.s.discoveryTx(r.e, false, r.finish)
}

// answer cerca nel codice la risposta a una domanda sola.
func (r *lookupRun) answer() error {
	in := dai.CodeInput{Goal: r.goal, Question: r.lookup.Question, Known: r.known, Looking: r.progress}
	webs := make([]string, len(r.targets))
	for i, t := range r.targets {
		r.progress(t.Name)
		snap, err := r.s.GitHub.ReadSnapshot(r.e.ctx, r.due.TenantID, t)
		if err != nil {
			return err
		}
		webs[i] = snap.Web
		in.Repos = append(in.Repos, dai.Repo{Name: snap.Name, Commit: snap.Commit, Files: snap.Files})
		r.lookup.Targets = append(r.lookup.Targets, dsc.LookupTarget{Name: snap.Name, Commit: snap.Commit, Partial: snap.Partial})
	}
	found, err := r.s.discoveryAI().LookInCode(r.e.ctx, r.run, in)
	if err != nil {
		return err
	}
	r.lookup.Outcome, r.lookup.Cost = found.Outcome, r.run.Cost
	r.lookup.Result = dsc.LookupResult{Answer: found.Answer, Unsure: found.Unsure, Evidence: []dsc.LookupProof{}}
	for _, p := range found.Evidence {
		r.lookup.Result.Evidence = append(r.lookup.Result.Evidence, proofAt(in.Repos[p.Repo].Name, webs[p.Repo], p))
	}
	return nil
}

func proofAt(repo, web string, p dai.Proof) dsc.LookupProof {
	return dsc.LookupProof{Repo: repo, File: p.File, Line: p.Line, Shows: p.Shows, URL: web + (&url.URL{Path: p.File}).EscapedPath() + "#L" + strconv.Itoa(p.Line)}
}

// prepare prende la domanda e sceglie repository e versione con i permessi di chi l'ha fatta.
func (r *lookupRun) prepare(tx pgx.Tx) error {
	h, err := r.e.writable(tx, r.due.DiscoveryID, false)
	if err != nil {
		return err
	}
	var tries int
	r.lookup, tries, err = dsc.ClaimLookup(r.e.ctx, tx, r.due)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return errLookupTaken
	case err != nil:
		return err
	case tries > lookupTries:
		return context.DeadlineExceeded
	}
	r.goal = h.Title + ". " + h.Goal
	if r.lookup.TopicID != "" {
		topic, err := dsc.FindTopic(r.e.ctx, tx, h.ID, r.lookup.TopicID)
		if err != nil {
			return err
		}
		r.known = topic.Title + "\n" + topic.Known
	}
	state, err := dsc.LoadAssistant(r.e.ctx, tx, h.ID)
	if err != nil {
		return err
	}
	r.run.Room = state.Limit - state.Spent
	allowed, targets, err := r.s.readableCode(tx, r.e)
	if err != nil {
		return err
	}
	if r.lookup.Kind == dsc.LookupReach {
		return r.prepareReach(tx, targets)
	}
	names, err := r.choose(tx, h, allowed, targets)
	if err != nil {
		return err
	}
	for _, name := range names {
		target := targets[name]
		if r.lookup.Production {
			sha, err := r.production(tx, target)
			if err != nil {
				return err
			}
			if sha == "" {
				continue
			}
			target.Commit, target.Branch = sha, ""
		}
		r.targets = append(r.targets, target)
	}
	if len(r.targets) == 0 {
		return errNoProduction
	}
	return nil
}

// choose usa il repository indicato; altrimenti quelli delle applicazioni nominate, o tutti se sono pochi.
func (r *lookupRun) choose(tx pgx.Tx, h discoveryHead, allowed []string, targets github.Targets) ([]string, error) {
	if len(allowed) == 0 {
		return nil, engine.ErrForbidden
	}
	if r.lookup.Repository != "" {
		if !slices.Contains(allowed, r.lookup.Repository) {
			return nil, engine.ErrForbidden
		}
		return []string{r.lookup.Repository}, nil
	}
	if len(allowed) == 1 {
		return allowed, nil
	}
	c := &companyContext{}
	texts := []string{r.lookup.Question, r.goal, r.known}
	if err := r.s.addApplicationEvidence(tx, r.e, h, r.lookup.Question, c, texts); err != nil {
		return nil, err
	}
	found := chooseRepositories(allowed, dsc.Topics(texts...), c.Applications, targets)
	if len(found) == 0 && len(allowed) <= maxLookupRepos {
		found = allowed
	}
	if len(found) == 0 {
		return nil, errNoRepository
	}
	return found, nil
}

// production è il commit installato in produzione; vuoto se non è conosciuto o chi chiede non lo può vedere.
func (r *lookupRun) production(tx pgx.Tx, target github.SourceTarget) (string, error) {
	live, _, err := r.e.analysisVisibility(tx)
	if err != nil || !live || !target.ApplicationVersion {
		return "", err
	}
	sha, err := devsecops.AnalysisRevision(r.e.ctx, tx, target.Repository, "production", "", "")
	if err != nil || len(sha) != 40 {
		return "", err
	}
	return sha, nil
}

// progress mostra che cosa si sta leggendo. Se non si riesce a scriverlo la ricerca va avanti lo stesso.
func (r *lookupRun) progress(looking string) {
	err := r.s.discoveryTx(r.e, false, func(tx pgx.Tx) error { return dsc.LookupProgress(r.e.ctx, tx, r.due, looking) })
	if ignoreGone(err) != nil {
		r.s.Log.Warn("avanzamento della ricerca nel codice", "error", err)
	}
}

// finish ricontrolla che chi ha chiesto possa ancora leggere quel codice e salva la risposta come fonte comune.
func (r *lookupRun) finish(tx pgx.Tx) error {
	ctx, id := r.e.ctx, r.due.DiscoveryID
	h, err := r.e.writable(tx, id, true)
	if err != nil {
		return err
	}
	if err := r.e.checkDiscoveryRights(tx); err != nil {
		return err
	}
	allowed, _, err := r.s.readableCode(tx, r.e)
	if err != nil {
		return err
	}
	for _, t := range r.targets {
		if !slices.Contains(allowed, t.Name) {
			return engine.ErrForbidden
		}
	}
	if r.lookup.Kind == dsc.LookupReach {
		if err := r.matchLinks(tx); err != nil {
			return err
		}
	}
	body := r.lookup.Body(func(key string) string { return i18n.T(r.run.Lang, key) })
	r.lookup.SourceID = db.NewID()
	// L'impronta comprende la domanda, non il testo: la stessa domanda rifatta più avanti è una risposta nuova.
	if err := dsc.InsertSource(ctx, tx, id, r.lookup.SourceID, 1, clip.Runes(r.lookup.Question, 240), "code", body, dsc.Hash(r.due.ID+body), false); err != nil {
		return err
	}
	if r.lookup.TopicID != "" {
		if _, err := saveMaterial(tx, r.e, h, dsc.Material{SourceID: r.lookup.SourceID, TopicID: r.lookup.TopicID}); err != nil {
			return err
		}
	}
	if err := dsc.AddUse(ctx, tx, id, "code", r.run.Cost, r.run.Tokens); err != nil {
		return err
	}
	if err := dsc.FinishLookup(ctx, tx, r.due, r.lookup); err != nil {
		return err
	}
	// Per gli altri è una novità, come una fonte aggiunta da una persona.
	if err := dsc.Touch(ctx, tx, id); err != nil {
		return err
	}
	return r.e.auditDiscovery(tx, id, "ai.code", assistantAudit{Tokens: r.run.Tokens, Sources: len(r.targets)})
}

// chooseRepositories sceglie fino a tre repository: quelli delle applicazioni nominate, poi quelli il cui nome c'entra
// con la domanda. Il codice applicativo viene prima delle fonti di supporto.
func chooseRepositories(allowed, topics []string, apps []guidedhttp.GuideMatch, targets github.Targets) []string {
	var found []string
	for _, repo := range allowed {
		_, name, _ := strings.Cut(strings.ToLower(strings.TrimPrefix(repo, "https://github.com/")), "/")
		ref := targets[repo].Ref
		if slices.ContainsFunc(apps, func(app guidedhttp.GuideMatch) bool { return app.Key != "" && app.Key == ref }) ||
			slices.ContainsFunc(topics, func(t string) bool { return len(t) >= 3 && strings.Contains(name, t) }) {
			found = append(found, repo)
		}
	}
	slices.SortStableFunc(found, func(a, b string) int {
		primary := targets[a].Role.Application()
		if primary == targets[b].Role.Application() {
			return 0
		}
		if primary {
			return -1
		}
		return 1
	})
	return found[:min(maxLookupRepos, len(found))]
}
