package api

import (
	"context"
	"encoding/json"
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
	var model bool
	var repos []string
	err = tx.QueryRow(e.ctx, `select coalesce((select ai from discovery_config),true),coalesce((select repositories from discovery_config),'{}')`).Scan(&model, &repos)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	if in.Project != "" {
		if !e.admin || e.off["devsecops"] || !slices.Contains(repos, in.Project) || s.gh == nil {
			return c, engine.ErrForbidden
		}
		if in.Action == "file" {
			return c, nil
		}
	}
	preview := in.Action == "explore" && in.Kind == "auto" && in.Private
	if !preview && (!in.Consent || !slices.Contains([]string{"vision", "interview", "analysis", "candidate", "ask", "synthesis"}, in.Action)) || !model || s.ai == nil || len(in.Selected) > 20 || len([]rune(in.Text)) > 3000 {
		return c, engine.ErrForbidden
	}
	if !in.Private && (in.Project != "" || in.Kind != "" || h.Access == "read") {
		return c, engine.ErrForbidden
	}
	t, _, err := s.ai.Resolve(e.ctx, tx, ai.FeatureDrafts)
	if err != nil {
		return c, err
	}
	c.Model = t.Provider.ID + "@" + t.Model
	if quick, _, x := s.ai.Resolve(e.ctx, tx, ai.FeatureSummary); x == nil {
		c.Model += "/" + quick.Provider.ID + "@" + quick.Model
	}
	c.Goal = h.Title + "\n" + h.Goal
	c.Scope = h.Access + "|" + e.p.MemberID + "|" + id
	for _, ref := range in.Selected {
		sid, version, ok := strings.Cut(ref, ":")
		if !ok || !engine.IsUUID(sid) {
			return c, engine.ErrNotFound
		}
		var body, title, v string
		var private bool
		err = tx.QueryRow(e.ctx, `select version::text,title,body,private from discovery_sources where discovery_id=$1 and id=$2 order by version desc limit 1`, id, sid).Scan(&v, &title, &body, &private)
		if err != nil || v != version || private && !in.Private {
			return c, engine.ErrNotFound
		}
		c.add(title+" · v"+v, body)
	}
	rows, err := tx.Query(e.ctx, `select kind,content from (select distinct on(id) id,kind,content,version from discovery_notes where discovery_id=$1 and kind in('vision','decision','question','analysis','candidate') order by id,version desc) t where content->>'confirmed'='true' order by case kind when 'vision' then 0 when 'decision' then 1 when 'question' then 2 else 3 end,id limit 18`, id)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		var kind string
		var p dsc.Proposal
		if err = rows.Scan(&kind, &p); err != nil {
			rows.Close()
			return c, err
		}
		body := p.Body + " " + p.Answer
		if kind == "analysis" || kind == "candidate" {
			body = shortEvidence(body+" "+strings.Join(p.Requirements, " ")+" "+p.Impacts, 1800)
		}
		c.add(kind+" · "+p.Title, body)
	}
	if err = rows.Err(); err != nil {
		return c, err
	}
	if len(c.Texts) == 0 {
		c.add(h.Title, h.Goal)
	}
	if in.Kind == "auto" {
		err = s.relatedEvidence(tx, e, h, in, &c, repos)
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
			if hits, ok := data["matches"].([]guideMatch); ok {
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
	quiet(r)
	w.Header().Set("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	e, err := s.discoverySession(r.WithContext(ctx), p)
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	var input discoveryRequest
	if !decodeJSON(w, r, &input) {
		return
	}
	id := r.PathValue("id")
	if input.Tenant != p.TenantID || !engine.IsUUID(id) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	var c discoveryContext
	var work []discoveryPart
	var missing []discoveryPart
	lang := s.memberLang(r, p)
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
				x = tx.QueryRow(ctx, `select result->>'summary' from discovery_summaries where discovery_id=$1 and member_id=app_member() and digest=$2 and expires>now()`, id, part.digest).Scan(&summary)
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
		s.aiError(w, r, x)
	}
	if err != nil {
		fail(err)
		return
	}
	before := c.fingerprint()
	var file, commit string
	if input.Project != "" {
		file, commit, err = s.gh.DiscoveryFile(ctx, p.TenantID, input.Project, input.ID)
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
			var unique bool
			if x := tx.QueryRow(ctx, `select count(*)=1 from connector_repositories r
			  join integrations i on (i.tenant_id,i.id)=(r.tenant_id,r.integration_id)
			  where i.active and i.kind='github' and lower(r.full_name)=lower($1)
			  and r.missing_since is null and not r.archived`, repo).Scan(&unique); x != nil {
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
			writeJSON(w, 200, map[string]any{"evidence": info, "snapshot": digest})
			return
		}
		if input.Mapping["snapshot"] != digest {
			fail(engine.ErrConflict)
			return
		}
		for _, f := range info.Files {
			work = append(work, discoveryPart{text: f.Text, index: len(c.Texts)})
			c.add(f.Reference(), f.Text)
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
		writeJSON(w, 200, map[string]string{"file": file, "commit": commit})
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
		sources = append(sources, label+"\n"+file)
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
	out, err := s.ai.Discover(ctx, p.TenantID, e.actor, in)
	if err != nil {
		fail(err)
		return
	}
	err = s.discoveryTx(e, false, func(tx pgx.Tx) error {
		if x := recheck(tx); x != nil {
			return x
		}
		if len(missing) > 0 {
			if _, x := tx.Exec(ctx, `delete from discovery_summaries where expires<now() and member_id=app_member()`); x != nil {
				return x
			}
			_, x := tx.Exec(ctx, `insert into discovery_summaries(discovery_id,member_id,digest,result)values($1,app_member(),$2,jsonb_build_object('summary',$3::text)) on conflict do nothing`, id, missing[0].digest, out.Summary)
			if x != nil {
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
		writeJSON(w, 200, map[string]any{"remaining": len(missing) - 1, "partial": true, "cost": out.Cost, "tokens": out.Tokens})
		return
	}
	writeJSON(w, 200, map[string]any{"result": out, "labels": c.Labels, "personal": input.Private, "cost": out.Cost, "tokens": out.Tokens})
}

// A role or a membership may be revoked while the provider is working.
func (e *discoveryEnv) checkDiscoveryRights(tx pgx.Tx) error {
	var active bool
	if err := tx.QueryRow(e.ctx, `select exists(select from members where id=app_member() and member_type='standard' and status='active' and (access_until is null or access_until>now()))`).Scan(&active); err != nil {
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
