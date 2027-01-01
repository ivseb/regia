package handover

import (
	"context"

	"regia/internal/modules/handover/internal/handoversql"
)

// loadOpenWork legge il lavoro aperto assegnato alla persona, un tipo alla volta.
func loadOpenWork(ctx context.Context, q *handoversql.Queries, kind, memberID string) ([]Item, error) {
	var out []Item
	switch kind {
	case KindWork:
		rows, err := q.WorkItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindCondition:
		rows, err := q.ConditionItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindFinding:
		rows, err := q.FindingItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindTest:
		rows, err := q.TestItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindAuditRequest:
		rows, err := q.AuditRequestItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	}
	return nil, nil
}
