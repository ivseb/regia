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
	guidedhttp "regia/internal/api/guided"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
	"regia/internal/modules/knowledge"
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
	if in.Project != "" {
		if e.off["devsecops"] || !slices.Contains(repos, in.Project) || s.GitHub == nil {
			return c, engine.ErrForbidden
		}
		c.Manual = targets[in.Project]
		if in.Action == "file" {
			return c, nil
		}
	}
	preview := in.Action == "explore" && in.Kind == "auto" && in.Private
	if !preview && (!in.Consent || !slices.Contains([]string{"vision", "interview", "analysis", "candidate", "ask", "synthesis"}, in.Action)) || s.Assistant == nil || len(in.Selected) > 20 || len([]rune(in.Text)) > 3000 {
		return c, engine.ErrForbidden
	}
	if !in.Private && (in.Project != "" || in.Kind != "" || h.Access == "read") {
		return c, engine.ErrForbidden
	}
	t, _, err := s.Assistant.Resolve(e.ctx, tx, ai.FeatureDrafts)
	if err != nil {
		return c, err
	}
	c.Model = t.Provider.ID + "@" + t.Model
	if quick, _, x := s.Assistant.Resolve(e.ctx, tx, ai.FeatureSummary); x == nil {
		c.Model += "/" + quick.Provider.ID + "@" + quick.Model
	}
	c.Goal = h.Title + "\n" + h.Goal
	c.Scope = h.Access + "|" + e.p.MemberID + "|" + id
	for _, ref := range in.Selected {
		sid, version, ok := strings.Cut(ref, ":")
		if !ok || !engine.IsUUID(sid) {
			return c, engine.ErrNotFound
		}
		v, title, body, private, err := dsc.SourceForAssistant(e.ctx, tx, id, sid)
		if err != nil || v != version || private && !in.Private {
			return c, engine.ErrNotFound
		}
		c.add(title+" · v"+v, body)
	}
	notes, err := dsc.ConfirmedNotes(e.ctx, tx, id)
	if err != nil {
		return c, err
	}
	for _, n := range notes {
		kind, p := n.Kind, n.Content
		body := p.Body + " " + p.Answer
		if kind == "analysis" || kind == "candidate" {
			body = shortEvidence(body+" "+strings.Join(p.Requirements, " ")+" "+p.Impacts, 1800)
		}
		c.add(kind+" · "+p.Title, body)
	}
	if len(c.Texts) == 0 {
		c.add(h.Title, h.Goal)
	}
	if in.Kind == "auto" {
		err = s.relatedEvidence(tx, e, h, in, &c, repos, targets)
		return c, err
	}
	if in.Kind != "" {
		query := in.Mapping["query"]
		item, x := s.discoveryContext(tx, e, h, discoveryRequest{Kind: in.Kind, Title: in.Mapping["space"], Text: query})
		if x != nil {
			return c, x
		}
		switch data := item.(type) {
		case map[string]any:
			if hits, ok := data["hits"].([]knowledge.SearchHit); ok {
				for _, hit := range hits {
					var b strings.Builder
					for _, seg := range hit.Excerpt {
						b.WriteString(seg.Text)
					}
					c.add(hit.Key+" · "+hit.Title, b.String())
				}
			}
			if hits, ok := data["matches"].([]guidedhttp.GuideMatch); ok {
				for _, hit := range hits {
					c.add(hit.Key, hit.Code+" "+hit.App+" "+hit.Capability+" "+hit.Via)
				}
			}
		}
	}
	return c, nil
}

type discoveryPart struct {
	digest, text string
	index        int
}

func (s *Server) discoveryAssist(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	w.Header().Set("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	e, err := s.discoverySession(r.WithContext(ctx), p)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	var input discoveryRequest
	if !shared.DecodeJSON(w, r, &input) {
		return
	}
	id := r.PathValue("id")
	if input.Tenant != p.TenantID || !engine.IsUUID(id) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	var c discoveryContext
	var work []discoveryPart
	var missing []discoveryPart
	lang := s.MemberLang(r, p)
	err = s.discoveryTx(e, true, func(tx pgx.Tx) error {
		var x error
		c, x = s.discoveryInput(tx, e, id, input)
		if x != nil {
			return x
		}
		if input.Action == "explore" {
			return nil
		}
		if input.Action == "file" {
			if input.Project == "" {
				return engine.ErrForbidden
			}
			return nil
		}
		total := 0
		for i, t := range c.Texts {
			total += len(t)
			for _, part := range discoveryChunks(t) {
				if len(work) >= 100 {
					return engine.InvalidValue("sources", "Seleziona meno fonti per questa analisi.")
				}
				work = append(work, discoveryPart{dsc.Hash("dsc2|" + lang + "|" + c.Model + "|" + c.Scope + "|" + part), part, i})
			}
		}
		if total > 18000 {
			for i, part := range work {
				if len(part.text) < 1200 {
					continue
				}
				var summary string
				summary, x = dsc.CachedSummary(ctx, tx, id, part.digest)
				if errors.Is(x, pgx.ErrNoRows) {
					missing = append(missing, part)
				} else if x != nil {
					return x
				} else {
					work[i].text = summary
				}
			}
		}
		if len(missing) > 48 {
			return engine.InvalidValue("sources", "Riduci le fonti della sintesi.")
		}
		return nil
	})
	fail := func(x error) {
		if errors.Is(x, pgx.ErrNoRows) {
			x = engine.ErrNotFound
		}
		s.AiError(w, r, x)
	}
	if err != nil {
		fail(err)
		return
	}
	before := c.fingerprint()
	var file, commit string
	if input.Project != "" {
		file, commit, err = s.GitHub.DiscoveryFile(ctx, p.TenantID, c.Manual, input.ID)
		if err != nil {
			fail(engine.ErrNotFound)
			return
		}
		file = string([]rune(file)[:min(12000, len([]rune(file)))])
		if input.Action != "file" && input.Mapping["commit"] != commit {
			fail(engine.ErrConflict)
			return
		}
	}
	readRepos := map[string]bool{}
	if input.Project != "" {
		readRepos[input.Project] = true
	}
	recheck := func(tx pgx.Tx) error {
		if err := e.checkDiscoveryRights(tx); err != nil {
			return err
		}
		// If a connector was disabled during a read or a name is ambiguous
		// across GitHub hosts, do not release its source to the user or model.
		for repo := range readRepos {
			// Public URLs never resolve through a tenant integration. The fresh
			// input below still enforces the membership, modules and exact allowlist.
			if _, public := github.PublicDiscoveryRepo(repo); public {
				continue
			}
			unique, x := dsc.GithubRepositoryIsUnique(ctx, tx, repo)
			if x != nil {
				return x
			}
			if !unique {
				return engine.ErrConflict
			}
		}
		fresh, x := s.discoveryInput(tx, e, id, input)
		if x != nil {
			return x
		}
		if fresh.fingerprint() != before {
			return engine.ErrConflict
		}
		return nil
	}
	if c.Company != nil {
		info := *c.Company
		s.exploreCode(ctx, p.TenantID, &info)
		for _, file := range info.Files {
			readRepos[file.Repo] = true
		}
		digest := info.digest(before)
		if input.Action == "explore" {
			err = s.discoveryTx(e, false, func(tx pgx.Tx) error {
				if x := recheck(tx); x != nil {
					return x
				}
				if len(info.Repositories) > 0 {
					return e.auditDiscovery(tx, id, "repository.read", map[string]any{"files": len(info.Files)})
				}
				return nil
			})
			if err != nil {
				fail(err)
				return
			}
			shared.WriteJSON(w, 200, map[string]any{"evidence": info, "snapshot": digest})
			return
		}
		if input.Mapping["snapshot"] != digest || info.MissingRef || (input.Mapping["scope"] != "" && (info.Quota || info.Unavailable || len(info.Files) == 0)) {
			fail(engine.ErrConflict)
			return
		}
		for _, f := range info.Files {
			body := codeWithCatalog(f.Repo, f.Text, info.Targets...)
			work = append(work, discoveryPart{text: body, index: len(c.Texts)})
			c.add(f.Reference(), body)
		}
	}
	if input.Action == "file" {
		err = s.discoveryTx(e, false, func(tx pgx.Tx) error {
			if x := recheck(tx); x != nil {
				return x
			}
			return e.auditDiscovery(tx, id, "repository.read", map[string]any{"commit": commit})
		})
		if err != nil {
			fail(err)
			return
		}
		shared.WriteJSON(w, 200, map[string]string{"file": file, "commit": commit})
		return
	}

	sources := make([]string, len(c.Texts))
	for _, part := range work {
		sources[part.index] += part.text + "\n"
	}
	for i := range sources {
		sources[i] = c.Labels[i] + "\n" + sources[i]
	}
	if commit != "" {
		label := input.Project + "/" + input.ID + "@" + commit
		sources = append(sources, label+"\n"+codeWithCatalog(input.Project, file, c.Manual))
		c.Labels = append(c.Labels, label)
	}
	if len(sources) == 0 {
		fail(engine.InvalidValue("sources", "Seleziona almeno una fonte."))
		return
	}
	in := ai.DiscoveryInput{Task: input.Action, Question: input.Text, Goal: c.Goal, Sources: sources, Lang: lang}
	if len(missing) > 0 {
		in = ai.DiscoveryInput{Task: "extract", Lang: lang, Sources: []string{missing[0].text}}
	}
	if len(strings.Join(in.Sources, "")) > 105000 {
		fail(engine.InvalidValue("sources", "Riduci le fonti della sintesi."))
		return
	}
	if err = s.discoveryTx(e, true, recheck); err != nil {
		fail(err)
		return
	}
	out, err := s.Assistant.Discover(ctx, p.TenantID, e.actor, in)
	if err != nil {
		fail(err)
		return
	}
	err = s.discoveryTx(e, false, func(tx pgx.Tx) error {
		if x := recheck(tx); x != nil {
			return x
		}
		if len(missing) > 0 {
			if x := dsc.StoreSummary(ctx, tx, id, missing[0].digest, out.Summary); x != nil {
				return x
			}
		}
		return e.auditDiscovery(tx, id, "ai."+in.Task, map[string]any{"tokens": out.Tokens, "sources": len(in.Sources)})
	})
	if err != nil {
		fail(err)
		return
	}
	if len(missing) > 0 {
		shared.WriteJSON(w, 200, map[string]any{"remaining": len(missing) - 1, "partial": true, "cost": out.Cost, "tokens": out.Tokens})
		return
	}
	shared.WriteJSON(w, 200, map[string]any{"result": out, "labels": c.Labels, "personal": input.Private, "cost": out.Cost, "tokens": out.Tokens})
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
