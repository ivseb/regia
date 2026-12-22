package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	pgx "github.com/jackc/pgx/v5"

	guidedhttp "regia/internal/api/guided"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
	"regia/internal/modules/knowledge"
	"regia/internal/platform/i18n"
)

// Exploration does not contact the model. Rebuild the preview under the current
// identity on analysis and reject changed evidence instead of silently sending it.
type discoveryEvidence struct {
	Settings     *devsecops.DiscoverySettings `json:"settings,omitempty"`
	Production   map[string]string            `json:"production,omitempty"`
	codeTerms    []string
	MissingRef   bool                    `json:"missing_ref,omitempty"`
	Deep         bool                    `json:"deep,omitempty"`
	Targets      []github.SourceTarget   `json:"targets,omitempty"`
	Quota        bool                    `json:"quota,omitempty"`
	Topics       []string                `json:"topics"`
	Applications []guidedhttp.GuideMatch `json:"applications"`
	Documents    []knowledge.SearchHit   `json:"documents"`
	Related      []relatedItem           `json:"related,omitempty"`
	Repositories []string                `json:"repositories,omitempty"`
	PartialWork  bool                    `json:"partial_work,omitempty"`
	MoreRepos    bool                    `json:"more_repos,omitempty"`
	Files        []github.Evidence       `json:"files,omitempty"`
	Partial      bool                    `json:"partial,omitempty"`
	Unavailable  bool                    `json:"unavailable,omitempty"`
}

func evidenceTopics(c *discoveryContext, in discoveryRequest) ([]string, []string, error) {
	// La domanda precisa la ricerca ma non è una fonte da citare.
	materials := []string{c.Goal}
	if focus := strings.TrimSpace(in.Mapping["focus"]); focus != "" {
		if len([]rune(focus)) > 3000 {
			return nil, nil, engine.ErrForbidden
		}
		materials = append([]string{focus}, materials...)
	}
	for i, body := range c.Texts {
		// Le interviste lunghe non devono escludere le altre fonti.
		runes := []rune(body)
		if len(runes) > 18000 {
			runes = append(runes[:9000], runes[len(runes)-9000:]...)
		}
		materials = append(materials, c.Labels[i]+" "+string(runes))
	}
	topics := dsc.Topics(materials...)
	if len(in.Mapping["focus"]) > 0 {
		// Conserva i termini della domanda anche dopo molte interviste.
		focus := dsc.Topics(in.Mapping["focus"])
		terms := slices.Clone(focus[:min(3, len(focus))])
		for _, term := range topics {
			if !slices.Contains(terms, term) {
				terms = append(terms, term)
			}
		}
		topics = terms[:min(len(terms), 12)]
	}
	return materials, topics, nil
}

func (s *Server) relatedEvidence(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, c *discoveryContext, allowed []string, targets github.Targets) error {
	if !in.Private || in.Project != "" {
		return engine.ErrForbidden
	}
	materials, topics, err := evidenceTopics(c, in)
	if err != nil {
		return err
	}
	info := &discoveryEvidence{Topics: topics}
	c.Company = info
	if err := s.addApplicationEvidence(tx, e, h, in, c, info, materials); err != nil {
		return err
	}
	if err := s.addKnowledgeEvidence(tx, e, c, info, topics); err != nil {
		return err
	}
	linked, err := s.operationalEvidence(tx, e, h, c, materials)
	if err != nil {
		return err
	}
	if err = s.selectCode(tx, e, in, info, materials, allowed, linked, targets); err != nil {
		return err
	}
	if err = info.observeProduction(e, tx); err != nil {
		return err
	}
	if len(info.Production) > 0 {
		raw, x := json.Marshal(info.Production)
		if x != nil {
			return x
		}
		c.add(i18n.T(i18n.Lang(e.ctx), "discovery.settings.production"), string(raw))
	}
	return nil
}

// addApplicationEvidence cerca nel catalogo le applicazioni citate dalle fonti e le aggiunge al contesto.
func (s *Server) addApplicationEvidence(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, c *discoveryContext, info *discoveryEvidence, materials []string) error {
	if e.off["architecture"] || !e.actor.Has("element.read") {
		return nil
	}
	terms := dsc.Topics(applicationQuery(in.Mapping["focus"]), applicationQuery(strings.Join(materials, " ")))
	search := []rune(strings.Join(terms, " "))
	if len(search) > 1 {
		item, err := s.discoveryContext(tx, e, h, discoveryRequest{Kind: "architecture", Text: string(search[:min(4900, len(search))])})
		if err != nil {
			return err
		}
		info.Applications = item.(applicationMatches).Matches
		for _, m := range info.Applications {
			c.add(m.Key+" · "+m.App, "Catalog: "+m.Code+" "+m.App+" · capability: "+m.Capability+" · dependency via: "+m.Via)
		}
	}
	return nil
}

// addKnowledgeEvidence aggiunge al contesto i documenti della base di conoscenza pertinenti ai temi.
func (s *Server) addKnowledgeEvidence(tx pgx.Tx, e *discoveryEnv, c *discoveryContext, info *discoveryEvidence, topics []string) error {
	if e.off["knowledge"] || s.Knowledge == nil || !e.actor.Has("element.read") {
		return nil
	}
	hits, err := s.Knowledge.Related(e.ctx, tx, e.actor, topics)
	if err != nil {
		return err
	}
	for _, hit := range hits {
		var excerpt strings.Builder
		for _, segment := range hit.Excerpt {
			excerpt.WriteString(segment.Text)
		}
		if relevantExcerpt(hit.Title, excerpt.String(), topics) {
			info.Documents = append(info.Documents, hit)
			c.add(hit.Key+" · "+hit.Title, excerpt.String())
		}
	}
	return nil
}

func (s *Server) selectCode(tx pgx.Tx, e *discoveryEnv, in discoveryRequest, info *discoveryEvidence, materials, allowed, linked []string, targets github.Targets) error {
	topics := info.Topics
	repo := in.Mapping["repo"]
	if repo == "" {
		return nil
	}
	if s.GitHub == nil || e.off["devsecops"] || len(allowed) == 0 {
		return engine.ErrForbidden
	}
	info.codeTerms = github.DiscoveryCodeTerms(materials, topics)
	if repo == "@auto" {
		switch in.Mapping["scope"] {
		case "production", "release", "vulnerability":
			// Un repository di supporto privo di deploy non rende incompleta la ricerca sulla versione dell'applicazione.
			allowed = slices.DeleteFunc(slices.Clone(allowed), func(repo string) bool { return !targets[repo].ApplicationVersion })
		}
		info.Repositories, info.MoreRepos = chooseRepositories(allowed, linked, topics, info.Applications, targets)
	} else if slices.Contains(allowed, repo) {
		info.Repositories = []string{repo}
	} else {
		return engine.ErrForbidden
	}
	if err := s.checkAnalysisScope(e, tx, in.Mapping); err != nil {
		return err
	}
	return info.selectRevisions(e, tx, in.Mapping, targets)
}

// Il collegamento confermato nel catalogo vale anche per gli URL pubblici.
// L'unica sorgente disponibile può comunque appartenere a un'altra applicazione.
func chooseRepositories(allowed, linked, topics []string, apps []guidedhttp.GuideMatch, targets github.Targets) ([]string, bool) {
	for _, app := range apps {
		for _, repo := range allowed {
			if app.Key != "" && targets[repo].Ref == app.Key {
				linked = append(linked, repo)
			}
		}
	}
	var found []string
	for _, mapped := range linked {
		for _, repo := range allowed {
			if strings.EqualFold(repo, mapped) && !slices.Contains(found, repo) {
				found = append(found, repo)
			}
		}
	}
	for _, repo := range allowed {
		_, name, _ := strings.Cut(strings.ToLower(strings.TrimPrefix(repo, "https://github.com/")), "/")
		if !slices.Contains(found, repo) && (len(allowed) == 1 && len(apps) == 0 && len(linked) == 0 || slices.ContainsFunc(topics, func(t string) bool { return len(t) >= 3 && strings.Contains(name, t) })) {
			found = append(found, repo)
		}
	}
	// Nel limite di lettura viene prima il codice applicativo, poi le fonti di supporto.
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
	return found[:min(3, len(found))], len(found) > 3
}

func (s *Server) exploreCode(ctx context.Context, tenant string, info *discoveryEvidence) {
	if len(info.Targets) == 0 || info.MissingRef {
		return
	}
	terms := slices.Clone(info.codeTerms)
	for _, m := range info.Applications {
		terms = append(terms, strings.ToLower(m.Code))
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	// Collect in repository order so identical previews have identical fingerprints.
	type result struct {
		files   []github.Evidence
		partial bool
		err     error
	}
	results := make([]result, len(info.Targets))
	var group sync.WaitGroup
	for i, repo := range info.Targets {
		group.Add(1)
		go func() {
			defer group.Done()
			results[i].files, results[i].partial, results[i].err = s.GitHub.DiscoverEvidence(ctx, tenant, repo, terms, info.Deep && len(info.Targets) == 1)
		}()
	}
	group.Wait()
	for _, r := range results {
		if errors.Is(r.err, github.ErrDiscoveryQuota) {
			info.Quota = true
		} else {
			info.Unavailable = info.Unavailable || r.err != nil
		}
		info.Partial = info.Partial || r.partial
		info.Files = append(info.Files, r.files...)
	}
}

// Il collegamento è quello autorizzato nel catalogo. Una corrispondenza
// testuale con il nome di un'applicazione non basta per attribuirle un file.
func codeWithCatalog(repo, body string, targets ...github.SourceTarget) string {
	for _, target := range targets {
		if target.Name == repo && target.Ref != "" {
			if target.Role != "" {
				body = "repository_role=" + string(target.Role) + "\n" + body
			}
			return "catalog_application=" + target.Ref + "\n" + body
		}
	}
	return body
}

// L'impronta comprende gli estratti e il perimetro di lettura autorizzato.
func (v discoveryEvidence) digest(base string) string {
	data, _ := json.Marshal(v)
	return dsc.Hash(base + string(data))
}
