//go:build devtools

package bench

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

// gen accumula le righe per COPY e le scrive a lotti in una transazione.
type gen struct {
	tables map[string][][]any
	order  []string
	cols   map[string][]string
}

func newGen() *gen { return &gen{tables: map[string][][]any{}, cols: map[string][]string{}} }

func (g *gen) add(table string, cols []string, row ...any) {
	if _, ok := g.cols[table]; !ok {
		g.cols[table] = cols
		g.order = append(g.order, table)
	}
	g.tables[table] = append(g.tables[table], row)
}

func (g *gen) rows() int {
	n := 0
	for _, r := range g.tables {
		n += len(r)
	}
	return n
}

func (g *gen) flush(ctx context.Context, d *db.DB) error {
	if g.rows() == 0 {
		return nil
	}
	err := pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		for _, t := range g.order {
			if len(g.tables[t]) == 0 {
				continue
			}
			if _, err := tx.CopyFrom(ctx, pgx.Identifier{t}, g.cols[t], pgx.CopyFromRows(g.tables[t])); err != nil {
				return fmt.Errorf("copy %s: %w", t, err)
			}
		}
		return nil
	})
	g.tables = map[string][][]any{}
	return err
}

var (
	elemCols  = []string{"tenant_id", "id", "space_id", "type_id", "number", "title", "body_text", "state_id", "assignee_id", "reporter_id", "parent_id", "rank", "start_at", "due_at", "fields", "created_by", "updated_by", "created_at", "updated_at", "resolved_at"}
	actCols   = []string{"tenant_id", "element_id", "actor_id", "kind", "field_key", "added", "created_at"}
	valCols   = []string{"tenant_id", "element_id", "field_id", "ord", "v_num", "v_ref"}
	impCols   = []string{"tenant_id", "element_id", "request_id", "application_id", "team_id", "change_kind", "estimate_effort_days"}
	revCols   = []string{"tenant_id", "element_id", "review_type_id", "unit_id", "template_id", "request_id", "mandatory", "stage", "answers", "required_total", "required_missing", "submitted_at", "due_on", "outcome", "outcome_label", "outcome_polarity", "decided_at", "decided_by"}
	reqCols   = []string{"tenant_id", "element_id", "request_id", "impact_id", "scope", "origin", "category", "verification_criterion", "verifier_unit_id", "stage", "created_at"}
	cellCols  = []string{"tenant_id", "id", "requirement_element_id", "target_element_id", "request_id", "status", "progress", "implemented_by", "implemented_at", "verified_by", "verified_at", "decided_at", "updated_at"}
	relCols   = []string{"tenant_id", "id", "type_id", "source_id", "target_id", "created_by", "created_at"}
	comCols   = []string{"tenant_id", "id", "element_id", "author_id", "body", "body_text", "created_at", "updated_at"}
	notifCols = []string{"tenant_id", "id", "member_id", "element_id", "kind", "payload", "read_at", "created_at"}
)

// elem aggiunge un elemento con la sua attività di creazione.
func (g *gen) elem(x *ids, id, space, typ string, number int64, title, body string, st state, assignee, reporter, parent, rank any,
	start, due any, fields string, created, updated time.Time) {
	var resolved any
	if st.cat == "done" || st.cat == "cancelled" {
		resolved = updated
	}
	g.add("elements", elemCols, x.tenant, id, space, typ, number, title, body, st.id, assignee, reporter, parent, rank, start, due, fields, reporter, reporter, created, updated, resolved)
	g.add("activities", actCols, x.tenant, id, reporter, "created", nil, `{}`, created)
}

func pick[T any](r *rand.Rand, s []T) T { return s[r.IntN(len(s))] }

func between(r *rand.Rand, a, b time.Time) time.Time {
	if !b.After(a) {
		return a
	}
	return a.Add(time.Duration(r.Int64N(int64(b.Sub(a)))))
}
