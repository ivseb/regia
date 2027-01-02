package search

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/visibility"
	"regia/internal/platform/i18n"
)

func (b *binder) bindSort(pl *plan) error {
	s := b.q.Sort
	if s == nil {
		pl.buckets = []bucket{byUpdate(nil)}
		return nil
	}
	f := b.cat.lookup(s.Name)
	if f == nil || !f.sortable() {
		return b.unsortableErr(s, f)
	}
	asc := s.Asc
	if !s.Explicit {
		asc = f.sortsAscending()
	}
	switch {
	case f.sys != nil:
		return b.sysSortBuckets(pl, f.sys, asc)
	case f.mod != nil:
		moduleSortBuckets(pl, f.mod, asc)
		return nil
	}
	return b.customSortBuckets(pl, f.custom, asc)
}

// byUpdate è il gruppo degli elementi che la chiave di ordinamento non distingue: dal più recente.
func byUpdate(pred func(sb *element.Sqlb) string) bucket {
	bk := bucket{expr: "e.updated_at", cast: "::timestamptz"}
	if pred != nil {
		bk.extra = &cond{pred: pred}
	}
	return bk
}

// customSortBuckets: prima gli elementi con un valore del campo personalizzato, poi quelli senza.
func (b *binder) customSortBuckets(pl *plan, cf *customField, asc bool) error {
	fieldID := cf.ID
	rest := "" // che cosa deve avere il valore per stare in uno dei gruppi prima dell'ultimo
	if cf.qkind() == qkEnum {
		if err := b.enumSortBuckets(pl, cf, asc); err != nil {
			return err
		}
		// Un'opzione tolta dall'elenco non ha un gruppo: l'elemento resta in fondo, non sparisce.
		rest = " and exists (select 1 from options o where o.tenant_id = v.tenant_id and o.id = v.v_ref and o.option_set_id = '" + *cf.OptionSetID + "'::uuid)"
	} else {
		col := "sv." + cf.col()
		cast := map[string]string{"v_num": "::numeric", "v_ts": "::timestamptz", "v_text": "::text"}[cf.col()]
		expr := col
		if cf.col() == "v_text" {
			expr = "text_sort_key(" + col + ")"
		}
		pl.buckets = append(pl.buckets, bucket{expr: expr, cast: cast, asc: asc, join: func(sb *element.Sqlb) string {
			return " join element_values sv on sv.tenant_id = e.tenant_id and sv.element_id = e.id and sv.field_id = " + sb.Arg(fieldID) +
				"::uuid and sv.ord = 0 and " + col + " is not null"
		}})
		rest = " and " + strings.Replace(col, "sv.", "v.", 1) + " is not null"
	}
	// Senza valore, in fondo.
	pl.buckets = append(pl.buckets, byUpdate(func(sb *element.Sqlb) string {
		return "not exists (select 1 from element_values v where v.tenant_id = e.tenant_id and v.element_id = e.id and v.field_id = " + sb.Arg(fieldID) + "::uuid and v.ord = 0" + rest + " offset 0)"
	}))
	return nil
}

// moduleSortBuckets: prima gli elementi con una data del modulo, poi quelli senza. Un elemento può avere più
// date (le vulnerabilità di un'applicazione): nei due versi conta la prima, così il decrescente è davvero
// l'inverso del crescente e nessun elemento compare due volte.
func moduleSortBuckets(pl *plan, mf *core.QueryField, asc bool) {
	cast := "::timestamptz"
	if mf.DateOnly {
		cast = "::date"
	}
	src := "(" + mf.Source + ") src"
	pl.buckets = []bucket{
		{expr: "sv.v", cast: cast, asc: asc, join: func(*element.Sqlb) string {
			return " join (select src.element_id, min(src.v) as v from " + src + " where src.v is not null group by src.element_id) sv on sv.element_id = e.id"
		}},
		byUpdate(func(*element.Sqlb) string {
			return "not exists (select 1 from " + src + " where src.element_id = e.id and src.v is not null offset 0)"
		}),
	}
}

// unsortableErr spiega che per quel campo non si ordina, con il nome che la persona vede.
func (b *binder) unsortableErr(s *QSort, f *qfield) error {
	name := s.Name
	if f != nil && f.custom != nil {
		name = f.custom.Name
	}
	e := qerr(b.q.Src, s.Pos, s.End, "%s", i18n.Tc(b.ctx, "query.unsortable", i18n.P{"name": name}))
	e.Code, e.Params = "query.unsortable", map[string]any{"name": name}
	return e
}

// Il numero della chiave (elements.ref): per i tipi con un prefisso proprio non è elements.number, che è
// progressivo dentro lo spazio. Gli indici della migrazione 0663 hanno queste stesse espressioni.
const (
	refNumberExpr = "split_part(e.ref, '-', 2)::bigint"
	refSortExpr   = "(split_part(e.ref, '-', 1) || ' ' || lpad(split_part(e.ref, '-', 2), 18, '0'))"
)

// sysSortBuckets costruisce i gruppi dell'ordinamento per un campo di sistema.
func (b *binder) sysSortBuckets(pl *plan, sf *sysField, asc bool) error {
	switch sf.key {
	case "updated", "created":
		pl.buckets = []bucket{{expr: sf.col, cast: "::timestamptz", asc: asc}}
	case "number":
		pl.buckets = []bucket{{expr: refNumberExpr, cast: "::bigint", asc: asc}}
	case "key":
		pl.buckets = []bucket{{expr: refSortExpr, cast: "::text", asc: asc}}
	case "title":
		pl.buckets = []bucket{{expr: "text_sort_key(e.title)", cast: "::text", asc: asc}}
	case "resolved", "start", "end":
		col := sf.col
		pl.buckets = []bucket{
			{expr: col, cast: "::timestamptz", asc: asc, extra: &cond{pred: func(*element.Sqlb) string { return col + " is not null" }}},
			byUpdate(func(*element.Sqlb) string { return col + " is null" }),
		}
	case "state":
		return b.stateBuckets(pl, asc)
	}
	return nil
}

// enumSortBuckets: un gruppo per opzione dell'elenco, nell'ordine dell'elenco.
func (b *binder) enumSortBuckets(pl *plan, cf *customField, asc bool) error {
	fieldID := cf.ID
	rows, err := b.tx.Query(b.ctx, `select id::text from options where option_set_id = $1 order by ordinal, lower(name), id`, *cf.OptionSetID)
	if err != nil {
		return err
	}
	opts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if !asc {
		reverse(opts)
	}
	for _, o := range opts {
		o := o
		pl.buckets = append(pl.buckets, bucket{expr: "e.updated_at", cast: "::timestamptz", extra: &cond{
			pred: func(sb *element.Sqlb) string {
				return "exists (select 1 from element_values v where v.tenant_id = e.tenant_id and v.element_id = e.id and v.field_id = " +
					sb.Arg(fieldID) + "::uuid and v.ord = 0 and v.v_ref = " + sb.Arg(o) + "::uuid offset 0)"
			},
			res: func(sb *element.Sqlb) string {
				return "select v.element_id from element_values v where v.field_id = " + sb.Arg(fieldID) + "::uuid and v.ord = 0 and v.v_ref = " + sb.Arg(o) + "::uuid"
			},
		}})
	}
	return nil
}

// stateBuckets: un gruppo per fase, nell'ordine del processo (solo le fasi possibili
// con i filtri di tipo, fase e aperta/chiusa), poi tutti gli altri: senza fase, o in una fase che il
// processo ha cambiato di categoria dopo il passaggio. Senza quest'ultimo gruppo sparirebbero dall'elenco.
func (b *binder) stateBuckets(pl *plan, asc bool) error {
	cats := []string{"todo", "in_progress", "done", "cancelled"}
	if pl.ftsOpen != nil && *pl.ftsOpen {
		cats = []string{"todo", "in_progress"}
	} else if pl.ftsOpen != nil {
		cats = []string{"done", "cancelled"}
	}
	rows, err := b.tx.Query(b.ctx, `select o.id::text from options o
		join option_sets os on os.tenant_id = o.tenant_id and os.id = o.option_set_id
		where os.kind = 'state'
		  and ($1::uuid[] is null or o.option_set_id in (select state_set_id from element_types where id = any($1::uuid[])))
		  and ($2::uuid[] is null or o.id = any($2::uuid[]))
		  and coalesce(o.category, 'todo') = any($3)
		order by o.ordinal, lower(o.name), o.id`, nilIfEmpty(pl.ftsTypes), nilIfEmpty(pl.ftsStates), cats)
	if err != nil {
		return err
	}
	states, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if !asc {
		reverse(states)
	}
	for _, id := range states {
		pl.buckets = append(pl.buckets, byUpdate(func(sb *element.Sqlb) string {
			return "e.state_id = " + sb.Arg(id) + "::uuid"
		}))
	}
	pl.buckets = append(pl.buckets, byUpdate(func(sb *element.Sqlb) string {
		if len(states) == 0 {
			return "true"
		}
		return "(e.state_id is null or not (e.state_id = any(" + sb.Arg(states) + "::uuid[])))"
	}))
	return nil
}

func reverse[T any](s []T) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

func uniq(s []string) []string {
	if len(s) < 2 {
		return s
	}
	seen := make(map[string]bool, len(s))
	out := s[:0:0]
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// resolveIDs esegue la query degli id di una condizione: nil, true se è densa.
func resolveIDs(ctx context.Context, tx pgx.Tx, c *cond) ([]string, bool, error) {
	if c.res == nil || QueryMaxIDs <= 0 {
		return nil, true, nil
	}
	sb := &element.Sqlb{Set: true}
	sql := "select r.id::text from (" + c.res(sb) + ") r(id) limit " + sb.Arg(QueryMaxIDs+1)
	rows, err := tx.Query(ctx, sql, sb.ExecArgs()...)
	if err != nil {
		return nil, false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, false, err
	}
	if len(ids) > QueryMaxIDs {
		return nil, true, nil
	}
	return uniq(ids), false, nil
}

// intersect: nil vale "nessun vincolo".
func intersect(a, b []string) []string {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	in := make(map[string]bool, len(b))
	for _, x := range b {
		in[x] = true
	}
	out := []string{}
	for _, x := range a {
		if in[x] {
			out = append(out, x)
		}
	}
	return out
}

// errNoMatch interrompe la ricerca quando i filtri non hanno corrispondenze.
var errNoMatch = errors.New("nessuna corrispondenza")

func (pl *plan) resolve(ctx context.Context, tx pgx.Tx) ([]string, error) {
	var ids []string
	for i := range pl.conds {
		r, dense, err := resolveIDs(ctx, tx, &pl.conds[i])
		if err != nil {
			return nil, err
		}
		if dense {
			continue
		}
		if ids = intersect(ids, r); len(ids) == 0 {
			return nil, errNoMatch
		}
	}
	return ids, nil
}

// buildBucket compone la query di un gruppo dell'ordinamento.
func buildBucket(pl *plan, bk *bucket, actor core.Actor, ids []string, mode textMode, cur *cursor, n int) (string, []any) {
	sb := &element.Sqlb{}
	where := planWhere(sb, pl, actor, ids, mode)
	join := ""
	if bk.join != nil {
		join = bk.join(sb)
	}
	if bk.extra != nil {
		where = append(where, bk.extra.pred(sb))
	}
	dir, cmp := "desc", "<"
	if bk.asc {
		dir, cmp = "asc", ">"
	}
	if cur != nil {
		where = append(where, fmt.Sprintf("(%s, e.id) %s (%s%s, %s::uuid)", bk.expr, cmp, sb.Arg(cur.V), bk.cast, sb.Arg(cur.ID)))
	}
	sql := "select" + visibility.ElementColumns + ", (" + bk.expr + ")::text" + visibility.ElementFrom + join +
		" where " + strings.Join(where, " and ") +
		fmt.Sprintf(" order by %s %s, e.id %s limit %s", bk.expr, dir, dir, sb.Arg(n))
	return sql, sb.ExecArgs()
}

// textPred: ricerca full-text valutata riga per riga (scorrimento dell'indice ordinato).
func textPred(sb *element.Sqlb, text, prefix string) string {
	var parts []string
	if text != "" {
		p := sb.Arg(text)
		parts = append(parts, "(websearch_to_tsquery('simple', unaccent("+p+")) || websearch_to_tsquery('italian', unaccent("+p+")))")
	}
	if prefix != "" {
		parts = append(parts, "to_tsquery('simple', unaccent("+sb.Arg(prefix)+"))")
	}
	return "e.search @@ (" + strings.Join(parts, " && ") + ")"
}

// numRange riconosce una condizione numerica semplice (un solo confronto o intervallo su
// v_num) e ne restituisce gli estremi; nil = estremo assente.
func numRange(col string, vals []bval, present bool) (lo any, loIncl bool, hi any, hiIncl bool, ok bool) {
	if col != "v.v_num" || present || len(vals) != 1 {
		return nil, false, nil, false, false
	}
	v := vals[0]
	switch v.op {
	case "eq":
		return v.a, true, v.a, true, true
	case "gt":
		return v.a, false, nil, false, true
	case "ge":
		return v.a, true, nil, false, true
	case "lt":
		return nil, false, v.a, false, true
	case "le":
		return nil, false, v.a, true, true
	case "range":
		if v.hasA {
			lo, loIncl = v.a, true
		}
		if v.hasB {
			hi, hiIncl = v.bb, true
		}
		return lo, loIncl, hi, hiIncl, lo != nil || hi != nil
	}
	return nil, false, nil, false, false
}
