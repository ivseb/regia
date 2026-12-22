package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (b *binder) bindSort(pl *plan) error {
	upd := bucket{expr: "e.updated_at", cast: "::timestamptz"}
	s := b.q.Sort
	if s == nil {
		pl.buckets = []bucket{upd}
		return nil
	}
	f := b.cat.lookup(s.Name)
	// Compatibilità con la prima versione: "ordina per: aggiornamento|creazione|numero".
	if f == nil || !f.sortable() {
		return b.unsortableErr(s, f)
	}
	asc := s.Asc
	if !s.Explicit {
		asc = (f.sys != nil && f.sys.asc) || (f.custom != nil && (f.custom.qkind() == qkText || f.custom.qkind() == qkEnum))
	}
	if f.sys != nil {
		return b.sysSortBuckets(pl, f.sys, asc)
	}
	cf := f.custom
	fieldID := cf.ID
	if cf.qkind() == qkEnum {
		if err := b.enumSortBuckets(pl, cf, asc); err != nil {
			return err
		}
	} else {
		col := "sv." + cf.col()
		cast := map[string]string{"v_num": "::numeric", "v_ts": "::timestamptz", "v_text": "::text"}[cf.col()]
		pl.buckets = append(pl.buckets, bucket{expr: col, cast: cast, asc: asc, join: func(sb *Sqlb) string {
			return " join element_values sv on sv.tenant_id = e.tenant_id and sv.element_id = e.id and sv.field_id = " + sb.Arg(fieldID) +
				"::uuid and sv.ord = 0 and " + col + " is not null"
		}})
	}
	// Senza valore, in fondo.
	pl.buckets = append(pl.buckets, bucket{expr: "e.updated_at", cast: "::timestamptz", extra: &cond{pred: func(sb *Sqlb) string {
		return "not exists (select 1 from element_values v where v.tenant_id = e.tenant_id and v.element_id = e.id and v.field_id = " + sb.Arg(fieldID) + "::uuid and v.ord = 0 offset 0)"
	}}})
	return nil
}

// unsortableErr spiega che il campo non si ordina e elenca quelli ordinabili.
func (b *binder) unsortableErr(s *QSort, f *qfield) error {
	var hint []string
	for _, x := range b.cat.fields {
		if x.sortable() {
			hint = append(hint, x.name)
		}
	}
	if f == nil {
		return b.err(s.Pos, s.End, "non si può ordinare per «%s»: usa %s", s.Name, strings.Join(hint, ", "))
	}
	return b.err(s.Pos, s.End, "«%s» non è ordinabile: usa %s", s.Name, strings.Join(hint, ", "))
}

// sysSortBuckets costruisce i gruppi dell'ordinamento per un campo di sistema.
func (b *binder) sysSortBuckets(pl *plan, sf *sysField, asc bool) error {
	switch sf.key {
	case "updated", "created":
		pl.buckets = []bucket{{expr: sf.col, cast: "::timestamptz", asc: asc}}
	case "number", "key":
		pl.buckets = []bucket{{expr: "e.number", cast: "::bigint", asc: asc}}
	case "title":
		pl.buckets = []bucket{{expr: "e.title", cast: "::text", asc: asc}}
	case "resolved", "start", "end":
		col := sf.col
		pl.buckets = []bucket{
			{expr: col, cast: "::timestamptz", asc: asc, extra: &cond{pred: func(*Sqlb) string { return col + " is not null" }}},
			{expr: "e.updated_at", cast: "::timestamptz", extra: &cond{pred: func(*Sqlb) string { return col + " is null" }}},
		}
	case "state":
		return b.stateBuckets(pl, asc)
	}
	return nil
}

// enumSortBuckets: un gruppo per opzione dell'elenco, nell'ordine dell'elenco.
func (b *binder) enumSortBuckets(pl *plan, cf *customField, asc bool) error {
	fieldID := cf.ID
	rows, err := b.tx.Query(b.ctx, `select id::text from options where option_set_id = $1 order by ordinal, lower(name)`, *cf.OptionSetID)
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
			pred: func(sb *Sqlb) string {
				return "exists (select 1 from element_values v where v.tenant_id = e.tenant_id and v.element_id = e.id and v.field_id = " +
					sb.Arg(fieldID) + "::uuid and v.ord = 0 and v.v_ref = " + sb.Arg(o) + "::uuid offset 0)"
			},
			res: func(sb *Sqlb) string {
				return "select v.element_id from element_values v where v.field_id = " + sb.Arg(fieldID) + "::uuid and v.ord = 0 and v.v_ref = " + sb.Arg(o) + "::uuid"
			},
		}})
	}
	return nil
}

// stateBuckets: un gruppo per fase, nell'ordine del processo (solo le fasi possibili
// con i filtri di tipo, fase e aperta/chiusa), poi gli elementi senza fase.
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
		order by o.ordinal, lower(o.name)`, nilIfEmpty(pl.ftsTypes), nilIfEmpty(pl.ftsStates), cats)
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
		id := id
		pl.buckets = append(pl.buckets, bucket{expr: "e.updated_at", cast: "::timestamptz", extra: &cond{pred: func(sb *Sqlb) string {
			return "e.state_id = " + sb.Arg(id) + "::uuid"
		}}})
	}
	if pl.ftsStates == nil {
		pl.buckets = append(pl.buckets, bucket{expr: "e.updated_at", cast: "::timestamptz", extra: &cond{pred: func(*Sqlb) string { return "e.state_id is null" }}})
	}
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
	sb := &Sqlb{Set: true}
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
func buildBucket(pl *plan, bk *bucket, actor Actor, ids []string, mode textMode, cur *cursor, n int) (string, []any) {
	sb := &Sqlb{}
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
	sql := "select" + ElementColumns + ", (" + bk.expr + ")::text" + ElementFrom + join +
		" where " + strings.Join(where, " and ") +
		fmt.Sprintf(" order by %s %s, e.id %s limit %s", bk.expr, dir, dir, sb.Arg(n))
	return sql, sb.ExecArgs()
}

// VisibleWhere sono le condizioni di visibilità di un elemento con alias a (le stesse di
// CanRead, in SQL): non cancellato né bozza, spazi riservati esclusi e, per chi non ha
// element.read sull'organizzazione, solo ciò che ha aperto, a cui è assegnato, che deve firmare, ciò in cui ha un ruolo, gli spazi in
// cui ha un ruolo che concede la lettura, il perimetro dei suoi incarichi su unità e, se interno, le
// unità aperte.
func VisibleWhere(sb *Sqlb, a string, actor Actor, sc SpaceScope) []string {
	where := []string{a + ".deleted_at is null", "not " + a + ".is_draft"}
	if !actor.Has("element.read") {
		me := sb.Arg(actor.MemberID)
		own := a + ".reporter_id = " + me + "::uuid or " + a + ".assignee_id = " + me + "::uuid or " + stakeholderOf(a+".id", me+"::uuid") +
			" or " + a + ".id = any((select signer_elements(" + me + "::uuid))::uuid[])"
		if len(sc.Granted) > 0 {
			own += " or " + a + ".space_id = any(" + sb.Arg(sc.Granted) + "::uuid[])"
		}
		// Il perimetro degli incarichi su unità; le unità aperte per i soli interni.
		if units := actor.Units["element.read"]; len(units) > 0 {
			own += " or " + a + ".unit_id = any(" + sb.Arg(units) + "::uuid[])"
			own += " or " + a + ".shared_read && " + sb.Arg(actor.Reach["element.read"]) + "::uuid[]"
		}
		own += " or (" + a + ".unit_id in (select id from org_units where visibility = 'open') and member_internal(" + me + "::uuid))"
		where = append(where, "("+own+")")
	}
	if len(sc.Hidden) > 0 {
		where = append(where, "not ("+a+".space_id = any("+sb.Arg(sc.Hidden)+"::uuid[]))")
	}
	if len(sc.ConfHidden) > 0 {
		where = append(where, ConfHiddenSQL(a, sb.Arg(sc.ConfHidden)))
	}
	if len(sc.TypeHidden) > 0 {
		where = append(where, "("+a+".type_id <> all("+sb.Arg(sc.TypeHidden)+"::uuid[]) or "+InvolvedSQL(a+".id", sb.Arg(actor.MemberID)+"::uuid")+")")
	}
	return where
}

// textPred: ricerca full-text valutata riga per riga (scorrimento dell'indice ordinato).
func textPred(sb *Sqlb, text, prefix string) string {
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
