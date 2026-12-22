package engine

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // fusi orari inclusi nel binario: le date relative usano il fuso del tenant

	"github.com/jackc/pgx/v5"
)

// Dalla query analizzata al piano: campi e valori risolti sul tenant, condizioni SQL
// parametrizzate (mai testo dell'utente nell'SQL) e ordinamento in "gruppi" con cursore.
//
// Strategia di prestazioni (architecture.md §7):
//   - tipo, fase e spazio restano predicati sulle colonne, già risolti in id: Postgres
//     scorre l'indice ordinato (tipo|stato, updated_at, id) e si ferma alla pagina;
//   - gli altri filtri (campi personalizzati, persone, date, team, applicazioni...) si
//     risolvono prima in id con il loro indice, fino a QueryMaxIDs: se sono selettivi la
//     pagina si costruisce su quegli id, se sono densi restano predicati valutati
//     scorrendo l'indice ordinato (la pagina si riempie presto);
//   - l'ordinamento per fase o per un campo a elenco è una sequenza di gruppi (una fase
//     per volta, nell'ordine del processo), ognuno letto con l'indice per data;
//     l'ordinamento per una colonna con valori nulli ha i nulli in un gruppo finale.

// Le sottoquery exists dei predicati finiscono con "offset 0": così Postgres non le
// trasforma in una tabella hash di tutte le corrispondenze (centinaia di migliaia di righe
// per un filtro denso) ma le valuta riga per riga mentre scorre l'indice ordinato, e si
// ferma alla pagina (benchmark del 2026-11-24: da 34 a 0,4 ms su 300.000 elementi).

// QueryMaxIDs è il numero massimo di id in cui si risolve un filtro: oltre, il filtro è
// denso e resta un predicato. Regolabile per i test (0 = mai risolvere).
var QueryMaxIDs = 5000

// Sqlb raccoglie i parametri di una query. set: la query è una risoluzione in id
// (resolveIDs), dove una sottoquery annidata al primo livello si scrive come insieme (inSQL);
// nested: la query contiene una sottoquery annidata.
type Sqlb struct {
	Args   []any
	Set    bool
	Nested bool
}

func (b *Sqlb) Arg(v any) string {
	b.Args = append(b.Args, v)
	return "$" + strconv.Itoa(len(b.Args))
}

// ExecArgs sono gli argomenti per eseguire la query. Con una sottoquery annidata si esegue
// senza istruzione preparata, quindi sempre con il piano per i valori veri: il piano generico
// (che Postgres sceglie dalla sesta esecuzione di un'istruzione preparata) non conosce tipi,
// fasi e id della sottoquery, sbaglia il verso dei join (3,5 → 155 ms) e confronta gli elenchi
// di id uno per uno invece che con una tabella hash (benchmark.md, 2026-12-01).
func (b *Sqlb) ExecArgs() []any {
	if b.Nested {
		return append([]any{pgx.QueryExecModeCacheDescribe}, b.Args...)
	}
	return b.Args
}

// cond è una condizione su "e" (elements).
type cond struct {
	pred func(b *Sqlb) string
	// res, se presente, è una query che restituisce gli id degli elementi che possono
	// corrispondere (un superinsieme va bene: il predicato vale comunque).
	res func(b *Sqlb) string
}

// bucket è un gruppo dell'ordinamento: gli elementi che soddisfano extra, ordinati per expr.
type bucket struct {
	extra *cond
	join  func(b *Sqlb) string
	expr  string
	cast  string
	asc   bool
}

type plan struct {
	conds []cond
	// Filtri passati anche a fts_match (indice GIN): solo quelli semplici e positivi.
	ftsTypes, ftsStates, ftsSpaces []string
	ftsOpen                        *bool
	text, prefix                   string // testo libero e prefissi (tsquery)
	key                            *keyRef
	buckets                        []bucket
	none                           bool // la query non può avere risultati
	// Accesso per spazio (space_access.go): spazi riservati nascosti all'attore e spazi
	// leggibili grazie a un ruolo sullo spazio.
	scope SpaceScope
}

// keyRef: il testo libero è una chiave (DEM-12, WP-3 o una chiave di prima, alias).
type keyRef struct {
	ref string
}

type binder struct {
	ctx   context.Context
	tx    pgx.Tx
	actor Actor
	q     *Query
	cat   *catalog
	now   time.Time
	nowOK bool
	// svc e scope servono alle sottoquery (query_rel.go): si risolvono con la visibilità della persona.
	svc   *Service
	scope *SpaceScope
	rels  []relName // tipi di relazione del tenant, letti alla prima clausola di relazione
}

func (b *binder) err(pos, end int, format string, args ...any) error {
	return qerr(b.q.Src, pos, end, format, args...)
}

var tzCache sync.Map // tenant -> *time.Location

// clock è l'ora corrente nel fuso del tenant (Europe/Rome se non indicato).
func (b *binder) clock() (time.Time, error) {
	if b.nowOK {
		return b.now, nil
	}
	var tenant, tz string
	if err := b.tx.QueryRow(b.ctx, `select app_tenant()::text, coalesce((select default_timezone from tenants where id = app_tenant()), 'Europe/Rome')`).Scan(&tenant, &tz); err != nil {
		return time.Time{}, err
	}
	loc, _ := tzCache.Load(tenant + "|" + tz)
	if loc == nil {
		l, err := time.LoadLocation(tz)
		if err != nil {
			l, _ = time.LoadLocation("Europe/Rome")
		}
		tzCache.Store(tenant+"|"+tz, l)
		loc = l
	}
	b.now, b.nowOK = queryNow().In(loc.(*time.Location)), true
	return b.now, nil
}

// queryNow è l'ora usata per le date relative (sostituibile nei test).
var queryNow = time.Now

// plan risolve la query sul tenant. Non esegue i filtri: lo fa Search.
func (s *Service) plan(ctx context.Context, tx pgx.Tx, actor Actor, q *Query) (*plan, error) {
	cat, err := s.catalog(ctx, tx)
	if err != nil {
		return nil, err
	}
	b := &binder{ctx: ctx, tx: tx, actor: actor, q: q, cat: cat, svc: s}
	return b.bind(q)
}

// bind costruisce il piano di q (la query o una sua sottoquery) con il binder b.
func (b *binder) bind(q *Query) (*plan, error) {
	q0 := b.q
	b.q = q
	defer func() { b.q = q0 }()
	cat := b.cat
	pl := &plan{}
	for i := range q.Clauses {
		c := &q.Clauses[i]
		f := cat.lookup(c.Name)
		var rel *relSpec
		if f == nil {
			var err error
			if rel, err = b.relation(c.Name); err != nil {
				return nil, err
			}
			if rel == nil {
				return nil, b.err(c.NamePos, c.NameEnd, "«%s» non è un campo né una relazione: usa tipo, fase, spazio, assegnatario, aggiornata, collegata, un campo personalizzato… (l'autocompletamento li propone)", c.Name)
			}
		}
		if len(c.Values) == 0 {
			return nil, b.err(c.Pos, c.End, "manca il valore di «%s»", c.Name)
		}
		var cd cond
		var err error
		if rel != nil {
			cd, err = b.bindRelation(pl, rel, c)
		} else {
			if err := b.subAllowed(f, c); err != nil {
				return nil, err
			}
			cd, err = b.bindClause(pl, f, c)
		}
		if err != nil {
			return nil, err
		}
		if c.Negated {
			p := cd.pred
			cd = cond{pred: func(sb *Sqlb) string {
				return sb.Row(func() string { return "not coalesce((" + p(sb) + "), false)" })
			}}
		}
		pl.conds = append(pl.conds, cd)
	}
	if err := b.bindText(pl); err != nil {
		return nil, err
	}
	if err := b.bindSort(pl); err != nil {
		return nil, err
	}
	sc, err := b.spaceScope()
	if err != nil {
		return nil, err
	}
	pl.scope = sc
	return pl, nil
}

// spaceScope: spazi nascosti e concessi all'attore, letti una volta per query.
func (b *binder) spaceScope() (SpaceScope, error) {
	if b.scope == nil {
		sc, err := b.svc.ScopeOf(b.ctx, b.tx, b.actor)
		if err != nil {
			return sc, err
		}
		b.scope = &sc
	}
	return *b.scope, nil
}

// ---------------------------------------------------------------------------
// Clausole

func (b *binder) bindClause(pl *plan, f *qfield, c *QClause) (cond, error) {
	switch {
	case f.custom != nil:
		return b.bindCustom(f, c)
	case f.mod != nil:
		return b.bindModule(f, c)
	}
	sf := f.sys
	switch sf.kind {
	case qkType:
		return b.bindType(pl, c)
	case qkState:
		return b.bindState(pl, c)
	case qkSpace:
		return b.bindSpace(pl, c)
	case qkMember:
		ids, flags, err := b.members(c, f)
		if err != nil {
			return cond{}, err
		}
		return columnCond(sf, refVals(ids, flags), true), nil
	case qkElement:
		return b.bindElementClause(sf, c, f)
	case qkDate:
		vals, err := b.dates(c, f)
		if err != nil {
			return cond{}, err
		}
		return columnCond(sf, vals, true), nil
	case qkNumber:
		vals, err := b.numbers(c, f, true)
		if err != nil {
			return cond{}, err
		}
		return columnCond(sf, vals, true), nil
	case qkKey:
		return b.bindKey(c, f)
	case qkWatch:
		return b.bindWatchClause(c, f)
	case qkText:
		return cond{}, b.err(c.Pos, c.End, "«%s» serve solo per ordinare: per cercare nel testo scrivi le parole senza campo", c.Name)
	}
	return cond{}, b.err(c.Pos, c.End, "campo «%s» non filtrabile", c.Name)
}

// bindElementClause risolve i riferimenti a elementi e segnala il primo valore «uguale» che non trova nulla.
func (b *binder) bindElementClause(sf *sysField, c *QClause, f *qfield) (cond, error) {
	ids, matched, flags, err := b.elementRefs(c, f, "", false)
	if err != nil {
		return cond{}, err
	}
	for i, v := range c.Values {
		if v.Op == "eq" && !matched[i] {
			if k := refKey(v); !KeyRe.MatchString(k) && !UuidRe.MatchString(k) {
				return cond{}, b.err(v.Pos, v.End, "«%s» non è una chiave: scrivi ad esempio DEM-12", v.A)
			}
			return cond{}, b.err(v.Pos, v.End, "elemento «%s» inesistente", v.A)
		}
	}
	return columnCond(sf, refVals(ids, flags), true), nil
}

// bindWatchClause accetta solo persone esplicite: «vuoto» e «presente» non hanno senso per chi segue.
func (b *binder) bindWatchClause(c *QClause, f *qfield) (cond, error) {
	ids, flags, err := b.members(c, f)
	if err != nil {
		return cond{}, err
	}
	if flags.empty || flags.present {
		return cond{}, b.err(c.Pos, c.End, "per «%s» indica una persona, es. %s: me", c.Name, c.Name)
	}
	return watchCond(ids), nil
}

// bval è un valore già validato.
type bval struct {
	op     string // in | span | eq | gt | ge | lt | le | range | empty | present
	ids    []string
	subs   []subSQL // per «in»: sottoquery annidate oltre SubqueryMaxIDs (query_rel.go)
	sp     span
	a, bb  any // numeri o testi
	hasA   bool
	hasB   bool
	isOpen *bool // solo per la fase: aperta / chiusa
	day    bool  // span confrontato con una colonna date
}

func valSQL(b *Sqlb, col string, v bval) string {
	switch v.op {
	case "in":
		return inSQL(b, col, v.ids, v.subs)
	case "span":
		var parts []string
		bound := func(t time.Time) string {
			if v.day {
				return b.Arg(t.Format(time.DateOnly)) + "::date"
			}
			return b.Arg(t)
		}
		if v.sp.lo != nil {
			parts = append(parts, col+" >= "+bound(*v.sp.lo))
		}
		if v.sp.hi != nil {
			parts = append(parts, col+" < "+bound(*v.sp.hi))
		}
		if len(parts) == 0 {
			return col + " is not null"
		}
		return "(" + strings.Join(parts, " and ") + ")"
	case "eq":
		return col + " = " + b.Arg(v.a)
	case "gt":
		return col + " > " + b.Arg(v.a)
	case "ge":
		return col + " >= " + b.Arg(v.a)
	case "lt":
		return col + " < " + b.Arg(v.a)
	case "le":
		return col + " <= " + b.Arg(v.a)
	case "range":
		var parts []string
		if v.hasA {
			parts = append(parts, col+" >= "+b.Arg(v.a))
		}
		if v.hasB {
			parts = append(parts, col+" <= "+b.Arg(v.bb))
		}
		return "(" + strings.Join(parts, " and ") + ")"
	case "empty":
		return col + " is null"
	case "present":
		return col + " is not null"
	}
	return "false"
}

func orSQL(b *Sqlb, col string, vals []bval) string {
	if len(vals) > 1 {
		// Dentro un «or» una sottoquery annidata resta un predicato riga per riga (inSQL).
		return b.Row(func() string { return orSQLParts(b, col, vals) })
	}
	return orSQLParts(b, col, vals)
}

func orSQLParts(b *Sqlb, col string, vals []bval) string {
	parts := make([]string, 0, len(vals))
	for _, v := range vals {
		parts = append(parts, valSQL(b, col, v))
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return "(" + strings.Join(parts, " or ") + ")"
}

// columnCond: condizione su una colonna di elements; con un indice si risolve anche in id.
func columnCond(sf *sysField, vals []bval, resolvable bool) cond {
	c := cond{pred: func(b *Sqlb) string { return orSQL(b, sf.col, vals) }}
	if resolvable && sf.indexed {
		c.res = func(b *Sqlb) string {
			return "select e.id from elements e where " + orSQL(b, sf.col, vals) + " and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft"
		}
	}
	return c
}

// refFlags: «vuoto», «presente» e almeno una sottoquery (che può non trovare niente); subs
// sono le sottoquery annidate perché trovano più di SubqueryMaxIDs elementi.
type refFlags struct {
	empty, present, sub bool
	subs                []subSQL
}

func refVals(ids []string, f refFlags) []bval {
	var out []bval
	if len(ids) > 0 || f.sub {
		out = append(out, bval{op: "in", ids: ids, subs: f.subs})
	}
	if f.empty {
		out = append(out, bval{op: "empty"})
	}
	if f.present {
		out = append(out, bval{op: "present"})
	}
	return out
}

// noOps rifiuta operatori di confronto e intervalli per i campi a valori.
func (b *binder) noOps(c *QClause, v QValue, nullable bool) error {
	switch v.Op {
	case "eq":
		return nil
	case "empty", "present":
		if nullable {
			return nil
		}
		return b.err(v.Pos, v.End, "«%s» ha sempre un valore: «vuoto» e «presente» non servono", c.Name)
	}
	return b.err(v.Pos, v.End, "per «%s» indica dei valori, senza operatori né intervalli", c.Name)
}

func lowerAll(vs []QValue) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		if v.Op == "eq" {
			out = append(out, strings.ToLower(v.A))
		}
	}
	return out
}

// lookupNames esegue una query (id, nome in minuscolo) con $1 = nomi in minuscolo.
func (b *binder) lookupNames(sql string, args ...any) (map[string][]string, error) {
	rows, err := b.tx.Query(b.ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[name] = append(out[name], id)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Testo libero

// ---------------------------------------------------------------------------
// Ordinamento

// ---------------------------------------------------------------------------
// Esecuzione
