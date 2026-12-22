package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
)

type discoveryContext struct {
	Goal    string
	Texts   []string
	Labels  []string
	Model   string
	Scope   string
	Company *discoveryEvidence
	Manual  github.SourceTarget
}

func (c *discoveryContext) add(label, body string) {
	c.Texts = append(c.Texts, body)
	c.Labels = append(c.Labels, label)
}

func (c discoveryContext) fingerprint() string { b, _ := json.Marshal(c); return dsc.Hash(string(b)) }

func discoveryChunks(t string) []string {
	a := []rune(t)
	out := []string{}
	for len(a) > 0 {
		n := min(len(a), 12000)
		out = append(out, string(a[:n]))
		a = a[n:]
	}
	return out
}

func (s *Server) discoveryInput(tx pgx.Tx, e *discoveryEnv, id string, in discoveryRequest) (discoveryContext, error) {
	var c discoveryContext
	h, err := e.load(tx, id, false)
	if err != nil {
		return c, err
	}
	if h.Rev != in.Rev || h.Archived {
		return c, engine.ErrConflict
	}
	repos, targets, err := github.AllowedSources(e.ctx, tx, !e.off["architecture"], s.Engine, e.actor)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	if done, x := s.checkProjectSource(e, in, repos, targets, &c); x != nil || done {
		return c, x
	}
	if err := s.checkAssistantGate(h, in); err != nil {
		return c, err
	}
	if err := s.resolveDiscoveryModel(tx, e, &c); err != nil {
		return c, err
	}
	c.Goal = h.Title + "\n" + h.Goal
	c.Scope = h.Access + "|" + e.p.MemberID + "|" + id
	if err := addSelectedSources(tx, e, id, in, &c); err != nil {
		return c, err
	}
	if err := addConfirmedNotes(tx, e, id, &c); err != nil {
		return c, err
	}
	if len(c.Texts) == 0 {
		c.add(h.Title, h.Goal)
	}
	if in.Kind == "auto" {
		err = s.relatedEvidence(tx, e, h, in, &c, repos, targets)
		return c, err
	}
	if in.Kind != "" {
		return c, s.addKindEvidence(tx, e, h, in, &c)
	}
	return c, nil
}

// checkProjectSource verifica che il repository richiesto sia consentito; done è vero quando la sola lettura del file non ha bisogno del resto del contesto.
func (s *Server) checkProjectSource(e *discoveryEnv, in discoveryRequest, repos []string, targets github.Targets, c *discoveryContext) (done bool, err error) {
	if in.Project == "" {
		return false, nil
	}
	if e.off["devsecops"] || !slices.Contains(repos, in.Project) || s.GitHub == nil {
		return false, engine.ErrForbidden
	}
	c.Manual = targets[in.Project]
	return in.Action == "file", nil
}

// checkAssistantGate raccoglie le condizioni di consenso e di riservatezza senza le quali l'assistente non parte.
func (s *Server) checkAssistantGate(h discoveryHead, in discoveryRequest) error {
	preview := in.Action == "explore" && in.Kind == "auto" && in.Private
	if !preview && (!in.Consent || !slices.Contains([]string{"vision", "interview", "analysis", "candidate", "ask", "synthesis"}, in.Action)) || s.Assistant == nil || len(in.Selected) > 20 || len([]rune(in.Text)) > 3000 {
		return engine.ErrForbidden
	}
	if !in.Private && (in.Project != "" || in.Kind != "" || h.Access == "read") {
		return engine.ErrForbidden
	}
	return nil
}

// resolveDiscoveryModel registra i modelli usati, che entrano nell'impronta del contesto.
func (s *Server) resolveDiscoveryModel(tx pgx.Tx, e *discoveryEnv, c *discoveryContext) error {
	t, _, err := s.Assistant.Resolve(e.ctx, tx, ai.FeatureDrafts)
	if err != nil {
		return err
	}
	c.Model = t.Provider.ID + "@" + t.Model
	if quick, _, x := s.Assistant.Resolve(e.ctx, tx, ai.FeatureSummary); x == nil {
		c.Model += "/" + quick.Provider.ID + "@" + quick.Model
	}
	return nil
}

// addSelectedSources aggiunge al contesto le fonti scelte, ciascuna alla versione indicata.
func addSelectedSources(tx pgx.Tx, e *discoveryEnv, id string, in discoveryRequest, c *discoveryContext) error {
	for _, ref := range in.Selected {
		sid, version, ok := strings.Cut(ref, ":")
		if !ok || !engine.IsUUID(sid) {
			return engine.ErrNotFound
		}
		v, title, body, private, err := dsc.SourceForAssistant(e.ctx, tx, id, sid)
		if err != nil || v != version || private && !in.Private {
			return engine.ErrNotFound
		}
		c.add(title+" · v"+v, body)
	}
	return nil
}

// addConfirmedNotes aggiunge al contesto gli appunti già confermati, accorciando analisi e candidati.
func addConfirmedNotes(tx pgx.Tx, e *discoveryEnv, id string, c *discoveryContext) error {
	notes, err := dsc.ConfirmedNotes(e.ctx, tx, id)
	if err != nil {
		return err
	}
	for _, n := range notes {
		kind, p := n.Kind, n.Content
		body := p.Body + " " + p.Answer
		if kind == "analysis" || kind == "candidate" {
			body = shortEvidence(body+" "+strings.Join(p.Requirements, " ")+" "+p.Impacts, 1800)
		}
		c.add(kind+" · "+p.Title, body)
	}
	return nil
}

// addKindEvidence aggiunge le evidenze del tipo richiesto (conoscenza o applicazioni) alla ricerca dell'utente.
func (s *Server) addKindEvidence(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, c *discoveryContext) error {
	query := in.Mapping["query"]
	item, x := s.discoveryContext(tx, e, h, discoveryRequest{Kind: in.Kind, Title: in.Mapping["space"], Text: query})
	if x != nil {
		return x
	}
	switch data := item.(type) {
	case knowledgeHits:
		for _, hit := range data.Hits {
			var b strings.Builder
			for _, seg := range hit.Excerpt {
				b.WriteString(seg.Text)
			}
			c.add(hit.Key+" · "+hit.Title, b.String())
		}
	case applicationMatches:
		for _, hit := range data.Matches {
			c.add(hit.Key, hit.Code+" "+hit.App+" "+hit.Capability+" "+hit.Via)
		}
	}
	return nil
}

type discoveryPart struct {
	digest, text string
	index        int
}

// discoveryAssist chiede all'assistente di lavorare su una Discovery a partire dalle fonti scelte: visione, intervista, analisi, candidato, domanda o sintesi (campo action), oppure esplora il codice dell'organizzazione (explore) o restituisce un file di un repository (file).
// Per le azioni dell'assistente serve il consenso esplicito (consent); la lettura di un repository è registrata nel registro di audit.
func (s *Server) discoveryAssist(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	w.Header().Set("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	a, ok := s.beginAssist(ctx, w, r, p)
	if !ok || !a.collectSources() || !a.fetchRepositoryFile() {
		return
	}
	if a.c.Company != nil && a.exploreCompany() {
		return
	}
	if a.input.Action == "file" {
		a.answerFile()
		return
	}
	a.runAssistant()
}

// assistRun raccoglie lo stato di una richiesta all'assistente, condiviso tra i passi che la compongono.
type assistRun struct {
	s         *Server
	ctx       context.Context
	w         http.ResponseWriter
	r         *http.Request
	p         *auth.Principal
	e         *discoveryEnv
	input     discoveryRequest
	id        string
	lang      string
	c         discoveryContext
	work      []discoveryPart
	missing   []discoveryPart
	before    string
	file      string
	commit    string
	readRepos map[string]bool
}

// beginAssist apre la sessione e legge e controlla la richiesta; false se ha già risposto con un errore.
func (s *Server) beginAssist(ctx context.Context, w http.ResponseWriter, r *http.Request, p *auth.Principal) (*assistRun, bool) {
	e, err := s.discoverySession(r.WithContext(ctx), p)
	if err != nil {
		s.EngineError(w, r, err)
		return nil, false
	}
	var input discoveryRequest
	if !shared.DecodeJSON(w, r, &input) {
		return nil, false
	}
	id := r.PathValue("id")
	if input.Tenant != p.TenantID || !engine.IsUUID(id) {
		s.EngineError(w, r, engine.ErrForbidden)
		return nil, false
	}
	return &assistRun{s: s, ctx: ctx, w: w, r: r, p: p, e: e, input: input, id: id, lang: s.MemberLang(r, p)}, true
}

// fail traduce l'errore nella risposta dell'assistente.
func (a *assistRun) fail(x error) {
	if errors.Is(x, pgx.ErrNoRows) {
		x = engine.ErrNotFound
	}
	a.s.AiError(a.w, a.r, x)
}

// collectSources legge il contesto e divide le fonti in parti da elaborare; false se ha già risposto con un errore.
func (a *assistRun) collectSources() bool {
	err := a.s.discoveryTx(a.e, true, a.collectParts)
	if err != nil {
		a.fail(err)
		return false
	}
	a.before = a.c.fingerprint()
	return true
}

// collectParts costruisce, dentro la transazione, le parti da elaborare e quelle senza sintesi in cache.
func (a *assistRun) collectParts(tx pgx.Tx) error {
	var x error
	a.c, x = a.s.discoveryInput(tx, a.e, a.id, a.input)
	if x != nil {
		return x
	}
	if a.input.Action == "explore" {
		return nil
	}
	if a.input.Action == "file" {
		if a.input.Project == "" {
			return engine.ErrForbidden
		}
		return nil
	}
	total := 0
	for i, t := range a.c.Texts {
		total += len(t)
		for _, part := range discoveryChunks(t) {
			if len(a.work) >= 100 {
				return engine.InvalidValue("sources", "Seleziona meno fonti per questa analisi.")
			}
			a.work = append(a.work, discoveryPart{dsc.Hash("dsc2|" + a.lang + "|" + a.c.Model + "|" + a.c.Scope + "|" + part), part, i})
		}
	}
	if total > 18000 {
		if x := a.useCachedSummaries(tx); x != nil {
			return x
		}
	}
	if len(a.missing) > 48 {
		return engine.InvalidValue("sources", "Riduci le fonti della sintesi.")
	}
	return nil
}

// useCachedSummaries sostituisce le parti lunghe con la sintesi già in cache e annota quelle da riassumere.
func (a *assistRun) useCachedSummaries(tx pgx.Tx) error {
	for i, part := range a.work {
		if len(part.text) < 1200 {
			continue
		}
		summary, x := dsc.CachedSummary(a.ctx, tx, a.id, part.digest)
		if errors.Is(x, pgx.ErrNoRows) {
			a.missing = append(a.missing, part)
		} else if x != nil {
			return x
		} else {
			a.work[i].text = summary
		}
	}
	return nil
}

// fetchRepositoryFile legge dal repository il file richiesto e controlla che il commit atteso sia quello attuale.
func (a *assistRun) fetchRepositoryFile() bool {
	input := a.input
	if input.Project != "" {
		var err error
		a.file, a.commit, err = a.s.GitHub.DiscoveryFile(a.ctx, a.p.TenantID, a.c.Manual, input.ID)
		if err != nil {
			a.fail(engine.ErrNotFound)
			return false
		}
		a.file = string([]rune(a.file)[:min(12000, len([]rune(a.file)))])
		if input.Action != "file" && input.Mapping["commit"] != a.commit {
			a.fail(engine.ErrConflict)
			return false
		}
	}
	a.readRepos = map[string]bool{}
	if input.Project != "" {
		a.readRepos[input.Project] = true
	}
	return true
}

// recheck rilegge permessi e contesto dopo il lavoro del provider: se qualcosa è cambiato non rilascia nulla.
func (a *assistRun) recheck(tx pgx.Tx) error {
	if err := a.e.checkDiscoveryRights(tx); err != nil {
		return err
	}
	// If a connector was disabled during a read or a name is ambiguous
	// across GitHub hosts, do not release its source to the user or model.
	for repo := range a.readRepos {
		// Public URLs never resolve through a tenant integration. The fresh
		// input below still enforces the membership, modules and exact allowlist.
		if _, public := github.PublicDiscoveryRepo(repo); public {
			continue
		}
		unique, x := dsc.GithubRepositoryIsUnique(a.ctx, tx, repo)
		if x != nil {
			return x
		}
		if !unique {
			return engine.ErrConflict
		}
	}
	fresh, x := a.s.discoveryInput(tx, a.e, a.id, a.input)
	if x != nil {
		return x
	}
	if fresh.fingerprint() != a.before {
		return engine.ErrConflict
	}
	return nil
}

// exploreCompany esplora il codice dell'organizzazione; true se la richiesta è già conclusa (risposta o errore).
func (a *assistRun) exploreCompany() bool {
	info := *a.c.Company
	a.s.exploreCode(a.ctx, a.p.TenantID, &info)
	for _, file := range info.Files {
		a.readRepos[file.Repo] = true
	}
	digest := info.digest(a.before)
	if a.input.Action == "explore" {
		err := a.s.discoveryTx(a.e, false, func(tx pgx.Tx) error {
			if x := a.recheck(tx); x != nil {
				return x
			}
			if len(info.Repositories) > 0 {
				return a.e.auditDiscovery(tx, a.id, "repository.read", repositoryFilesAudit{Files: len(info.Files)})
			}
			return nil
		})
		if err != nil {
			a.fail(err)
			return true
		}
		shared.WriteJSON(a.w, 200, evidenceResponse{Evidence: info, Snapshot: digest})
		return true
	}
	if a.input.Mapping["snapshot"] != digest || info.MissingRef || (a.input.Mapping["scope"] != "" && (info.Quota || info.Unavailable || len(info.Files) == 0)) {
		a.fail(engine.ErrConflict)
		return true
	}
	for _, f := range info.Files {
		body := codeWithCatalog(f.Repo, f.Text, info.Targets...)
		a.work = append(a.work, discoveryPart{text: body, index: len(a.c.Texts)})
		a.c.add(f.Reference(), body)
	}
	return false
}

// answerFile restituisce il file del repository dopo aver ricontrollato i diritti e registrato la lettura.
func (a *assistRun) answerFile() {
	err := a.s.discoveryTx(a.e, false, func(tx pgx.Tx) error {
		if x := a.recheck(tx); x != nil {
			return x
		}
		return a.e.auditDiscovery(tx, a.id, "repository.read", repositoryCommitAudit{Commit: a.commit})
	})
	if err != nil {
		a.fail(err)
		return
	}
	shared.WriteJSON(a.w, 200, map[string]string{"file": a.file, "commit": a.commit})
}

// runAssistant compone le fonti, interroga il modello e registra l'esito nel registro.
func (a *assistRun) runAssistant() {
	c, input := &a.c, a.input
	sources := make([]string, len(c.Texts))
	for _, part := range a.work {
		sources[part.index] += part.text + "\n"
	}
	for i := range sources {
		sources[i] = c.Labels[i] + "\n" + sources[i]
	}
	if a.commit != "" {
		label := input.Project + "/" + input.ID + "@" + a.commit
		sources = append(sources, label+"\n"+codeWithCatalog(input.Project, a.file, c.Manual))
		c.Labels = append(c.Labels, label)
	}
	if len(sources) == 0 {
		a.fail(engine.InvalidValue("sources", "Seleziona almeno una fonte."))
		return
	}
	in := ai.DiscoveryInput{Task: input.Action, Question: input.Text, Goal: c.Goal, Sources: sources, Lang: a.lang}
	if len(a.missing) > 0 {
		in = ai.DiscoveryInput{Task: "extract", Lang: a.lang, Sources: []string{a.missing[0].text}}
	}
	if len(strings.Join(in.Sources, "")) > 105000 {
		a.fail(engine.InvalidValue("sources", "Riduci le fonti della sintesi."))
		return
	}
	if err := a.s.discoveryTx(a.e, true, a.recheck); err != nil {
		a.fail(err)
		return
	}
	out, err := a.s.Assistant.Discover(a.ctx, a.p.TenantID, a.e.actor, in)
	if err != nil {
		a.fail(err)
		return
	}
	a.storeAndReply(in, out)
}

// storeAndReply salva la sintesi parziale, scrive il registro e risponde col risultato.
func (a *assistRun) storeAndReply(in ai.DiscoveryInput, out ai.DiscoveryOutput) {
	err := a.s.discoveryTx(a.e, false, func(tx pgx.Tx) error {
		if x := a.recheck(tx); x != nil {
			return x
		}
		if len(a.missing) > 0 {
			if x := dsc.StoreSummary(a.ctx, tx, a.id, a.missing[0].digest, out.Summary); x != nil {
				return x
			}
		}
		return a.e.auditDiscovery(tx, a.id, "ai."+in.Task, assistantAudit{Tokens: out.Tokens, Sources: len(in.Sources)})
	})
	if err != nil {
		a.fail(err)
		return
	}
	if len(a.missing) > 0 {
		shared.WriteJSON(a.w, 200, partialResponse{Remaining: len(a.missing) - 1, Partial: true, Cost: out.Cost, Tokens: out.Tokens})
		return
	}
	shared.WriteJSON(a.w, 200, resultResponse{Result: out, Labels: a.c.Labels, Personal: a.input.Private, Cost: out.Cost, Tokens: out.Tokens})
}

// A role or a membership may be revoked while the provider is working.
func (e *discoveryEnv) checkDiscoveryRights(tx pgx.Tx) error {
	active, err := dsc.CurrentMemberStillActive(e.ctx, tx)
	if err != nil {
		return err
	}
	if !active {
		return engine.ErrForbidden
	}
	now, err := auth.MemberPermissions(e.ctx, tx, auth.Membership{TenantID: e.p.TenantID, MemberID: e.p.MemberID, MemberType: e.p.MemberType})
	if err != nil {
		return err
	}
	for _, perm := range e.actor.Permissions {
		if !slices.Contains(now, perm) {
			return engine.ErrForbidden
		}
	}
	return nil
}
