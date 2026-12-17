package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
	"regia/internal/modules/knowledge"
)

// Exploration does not contact the model. Rebuild the preview under the current
// identity on analysis and reject changed evidence instead of silently sending it.
type discoveryEvidence struct {
	Topics       []string              `json:"topics"`
	Applications []guideMatch          `json:"applications"`
	Documents    []knowledge.SearchHit `json:"documents"`
	Repository   string                `json:"repository,omitempty"`
	Files        []github.Evidence     `json:"files,omitempty"`
	Partial      bool                  `json:"partial,omitempty"`
	Unavailable  bool                  `json:"unavailable,omitempty"`
}

func (s *Server) relatedEvidence(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, c *discoveryContext, allowed []string) error {
	if !in.Private || in.Project != "" {
		return engine.ErrForbidden
	}
	// A follow-up question is passed separately to the model. Only reviewed sources
	// can change the evidence a user is asked to approve.
	materials := []string{c.Goal}
	for i, body := range c.Texts {
		// Clip each source separately to keep the preview bounded for long interviews.
		runes := []rune(body)
		if len(runes) > 18000 {
			runes = append(runes[:9000], runes[len(runes)-9000:]...)
		}
		materials = append(materials, c.Labels[i]+" "+string(runes))
	}
	topics := dsc.Topics(materials...)
	info := &discoveryEvidence{Topics: topics}
	c.Company = info
	if !e.off["architecture"] && e.actor.Has("element.read") {
		query := guideExclusions.ReplaceAllString(strings.Join(materials, " "), " ")
		terms := dsc.Topics(query)
		search := []rune(strings.Join(terms, " ") + " " + strings.Join(guideTokens(query), " "))
		if len(search) > 1 {
			item, err := s.discoveryContext(tx, e, h, discoveryRequest{Kind: "architecture", Text: string(search[:min(4900, len(search))])})
			if err != nil {
				return err
			}
			info.Applications = item.(map[string]any)["matches"].([]guideMatch)
			for _, m := range info.Applications {
				c.add(m.Key+" · "+m.App, "Catalog: "+m.Code+" "+m.App+" · capability: "+m.Capability+" · dependency via: "+m.Via)
			}
		}
	}
	if !e.off["knowledge"] && s.kb != nil && e.actor.Has("element.read") {
		hits, err := s.kb.Related(e.ctx, tx, e.actor, topics)
		if err != nil {
			return err
		}
		info.Documents = hits
		for _, hit := range hits {
			var excerpt strings.Builder
			for _, segment := range hit.Excerpt {
				excerpt.WriteString(segment.Text)
			}
			c.add(hit.Key+" · "+hit.Title, excerpt.String())
		}
	}
	if repo := in.Mapping["repo"]; repo != "" {
		if !e.admin || s.gh == nil || e.off["devsecops"] || !slices.Contains(allowed, repo) {
			return engine.ErrForbidden
		}
		info.Repository = repo
	}
	return nil
}

func (s *Server) exploreCode(ctx context.Context, tenant string, info *discoveryEvidence) {
	if info.Repository == "" {
		return
	}
	terms := slices.Clone(info.Topics)
	for _, m := range info.Applications {
		terms = append(terms, strings.ToLower(m.Code))
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var err error
	info.Files, info.Partial, err = s.gh.DiscoverEvidence(ctx, tenant, info.Repository, terms)
	info.Unavailable = err != nil
}

// Include the exact file snippets and the permission-scoped material in the digest.
func (v discoveryEvidence) digest(base string) string {
	data, _ := json.Marshal(v)
	return dsc.Hash(base + string(data))
}
