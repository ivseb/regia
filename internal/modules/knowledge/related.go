package knowledge

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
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
	rows, err := tx.Query(ctx, `with q as (select to_tsquery('simple',unaccent($2)) as query)
 select e.ref,e.title,ts_headline('simple',left(e.body_text,60000),q.query,$3),e.updated_at
 from elements e join kb_pages k on k.tenant_id=e.tenant_id and k.element_id=e.id cross join q
 where e.id in (select * from fts_match_prefix('', $2, 200,null,null,$1::uuid[],null))
 and e.space_id=any($1::uuid[]) and e.deleted_at is null and not e.is_draft
 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 order by ts_rank(e.search,q.query) desc,e.updated_at desc,e.ref limit 12`, ids, strings.Join(tokens, " | "), opts)
	if err != nil {
		return nil, err
	}
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SearchHit, error) {
		var hit SearchHit
		var excerpt string
		err := row.Scan(&hit.Key, &hit.Title, &excerpt, &hit.UpdatedAt)
		hit.Excerpt = segments(excerpt)
		return hit, err
	})
	if err != nil {
		return nil, err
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
