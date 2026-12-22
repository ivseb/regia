package knowledge

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"strings"
)

// Related searches the accessible spaces in one indexed lookup. Reading a space
// for administration does not imply the right to open its documents.
func (s *Service) Related(ctx context.Context, tx pgx.Tx, actor engine.Actor, terms []string) ([]SearchHit, error) {
	if len(terms) == 0 {
		return nil, nil
	}
	spaces, err := s.Spaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, sp := range spaces {
		if sp.Rights.Read {
			ids = append(ids, sp.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var tokens []string
	for _, term := range terms[:min(len(terms), 12)] {
		if p := prefixQuery(term); p != "" {
			tokens = append(tokens, p)
		}
	}
	if len(tokens) == 0 {
		return nil, nil
	}
	opts := "StartSel=" + hlStart + ", StopSel=" + hlStop + ", MaxWords=35, MinWords=12, MaxFragments=2"
	rows, err := knowledgesql.New(tx).Related(ctx, knowledgesql.RelatedParams{Query: strings.Join(tokens, " | "), Options: opts, SpaceIds: ids})
	if err != nil {
		return nil, err
	}
	candidates := make([]SearchHit, len(rows))
	for i, r := range rows {
		candidates[i] = SearchHit{Key: r.Key, Title: r.Title, Excerpt: segments(r.Excerpt), UpdatedAt: r.UpdatedAt}
	}
	var hits []SearchHit
	for _, hit := range candidates {
		if element, err := s.eng.Get(ctx, tx, actor, hit.Key); err == nil && element.TypeKey == TypePage {
			hits = append(hits, hit)
			if len(hits) >= 4 {
				break
			}
		}
	}
	return hits, nil
}
