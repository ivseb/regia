package search

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/visibility"
)

// Relazioni e sottoquery nel linguaggio di query.
//
//	tipo: application collegata: (tipo: risk fase: aperta)    applicazioni collegate a un rischio aperto
//	tipo: application "è usata da": (tipo: application)       nel verso del tipo di relazione
//	-collegata: presente                                       elementi senza collegamenti
//	genitore: (tipo: epic fase: aperta)                        figli di un'epic aperta
//
// Visibilità: una sottoquery si risolve con gli stessi limiti della ricerca (visibleWhere, le
// regole di CanRead in SQL): trova solo elementi che la persona può leggere, e «presente» conta
// solo i collegamenti verso elementi leggibili. Così una condizione non rivela mai che esiste
// un collegamento con un elemento nascosto. Una chiave scritta a mano che la persona non può
// leggere vale come inesistente.

// SubqueryMaxIDs è il numero massimo di elementi di una sottoquery che si leggono come elenco
// di id: fino a questo numero la condizione usa l'elenco (il piano di sempre); oltre, la
// sottoquery entra nella query come SQL annidato (subSQL), con la stessa visibilità, e non c'è
// più un tetto. Regolabile per i test (0 = sempre annidata).
var SubqueryMaxIDs = 2000

// subSQL è una sottoquery annidata: le sue condizioni su «e» (planWhere con l'attore).
type subSQL func(sb *element.Sqlb) string

// subRef è il risultato di una sottoquery: gli id trovati oppure, se sono più di
// SubqueryMaxIDs, la sottoquery annidata (sql non nil, ids vuoto).
type subRef struct {
	ids []string
	sql subSQL
}

// inSQL è la condizione «col è uno degli id o uno degli elementi delle sottoquery annidate».
// Senza id né sottoquery vale falso (col = any di un elenco vuoto), come un elenco vuoto.
//
// Una sottoquery annidata si scrive in due modi (misure in benchmark.md, 2026-12-01):
//   - nei predicati, exists per chiave primaria con «offset 0», valutato riga per riga mentre si
//     scorre l'indice ordinato: costa uguale con 3.000 o 300.000 elementi nella sottoquery e non
//     dipende dalla memoria di lavoro (con «in (select …)» Postgres univa tutti i 33.000 figli
//     di «genitore: (tipo: epic)» prima di ordinarli: 236 ms contro 0,8);
//   - nella risoluzione in id (sb.set), «col in (select …)», che Postgres trasforma in un join
//     scegliendo da che parte partire («genitore: (tipo: epic)» risolto in 6 ms invece dei 58
//     dello scorrimento di tutti gli elementi). Solo al primo livello della query e se è
//     l'unica alternativa: dentro un exists, un «or» o un «not» Postgres non può farne un join
//     (diventerebbe una tabella hash, o peggio una rilettura per ogni riga), quindi lì sb.row
//     torna al predicato riga per riga.
func inSQL(sb *element.Sqlb, col string, ids []string, subs []subSQL) string {
	var parts []string
	if len(ids) > 0 || len(subs) == 0 {
		if len(ids) == 1 {
			parts = append(parts, col+" = "+sb.Arg(ids[0])+"::uuid")
		} else {
			parts = append(parts, col+" = any("+sb.Arg(ids)+"::uuid[])")
		}
	}
	if len(subs) > 0 {
		sb.Nested = true
	}
	if sb.Set && len(parts) == 0 && len(subs) == 1 {
		return col + " in (select e.id" + visibility.ElementFrom + " where " + subs[0](sb) + ")"
	}
	for _, s := range subs {
		ref := col
		if strings.HasPrefix(col, "e.") {
			// La sottoquery ridefinisce «e»: la colonna passa da un alias suo.
			ref = "ref.id"
		}
		x := "exists (select 1" + visibility.ElementFrom + " where e.id = " + ref + " and " + s(sb) + " offset 0)"
		if ref != col {
			x = "exists (select 1 from (select " + col + ") ref(id) where " + x + ")"
		}
		parts = append(parts, x)
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return "(" + strings.Join(parts, " or ") + ")"
}

// linkWords sono i nomi della relazione generica: qualsiasi tipo, nei due versi.
var linkWords = map[string]bool{"collegata": true, "collegato": true, "collegate": true, "collegati": true, "collegamento": true,
	"collegamenti": true, "linked": true, "related": true, "relazione": true, "relation": true}

type relName struct{ ID, Key, Out, In string }

// relSpec è la relazione di una clausola: any = qualsiasi tipo nei due versi; altrimenti i tipi
// in cui l'elemento è origine (out) o destinazione (in). virt: relazione che non sta nella tabella
// delle relazioni ma in quella di un oggetto (gli impatti, ext_impact).
type relSpec struct {
	any     bool
	out, in []string
	virt    []relEnd
}

// Relazioni dagli impatti: un impatto lega una richiesta a
// un'applicazione, quindi «quali applicazioni sono impattate da richieste urgenti» si scrive
//
//	tipo: application impattata_da: (tipo: business_request urgenza: Alta)
//	tipo: business_request impatta: APP-12
//	tipo: application impatti: (tipo: impact fase: Stimato)
//
// Valgono solo se il tenant non ha un tipo di relazione con lo stesso nome.
// «impatta»/«impattata da» descrivono il perimetro corrente. «impatti» cerca
// i record e ne conserva lo storico, incluse le esclusioni motivate.
var impactRels = map[string][]relEnd{
	"impatta":      {{table: "scope_impacts", self: "r.request_id", other: "r.application_id"}},
	"impacts":      {{table: "scope_impacts", self: "r.request_id", other: "r.application_id"}},
	"impattata_da": {{table: "scope_impacts", self: "r.application_id", other: "r.request_id"}},
	"impattato_da": {{table: "scope_impacts", self: "r.application_id", other: "r.request_id"}},
	"impacted_by":  {{table: "scope_impacts", self: "r.application_id", other: "r.request_id"}},
	"impatti": {{table: "ext_impact", self: "r.application_id", other: "r.element_id"},
		{table: "ext_impact", self: "r.request_id", other: "r.element_id"}},
	"impact_items": {{table: "ext_impact", self: "r.application_id", other: "r.element_id"},
		{table: "ext_impact", self: "r.request_id", other: "r.element_id"}},
}

// ImpactRelations sono i nomi delle relazioni dagli impatti, per il catalogo delle domande sul grafo.
var ImpactRelations = []RelationInfo{
	{Key: "impatta", Outward: "richiesta → applicazioni su cui ha un impatto", Inward: "impattata_da"},
	{Key: "impattata_da", Outward: "applicazione ← richieste che hanno un impatto su di lei", Inward: "impatta"},
	{Key: "impatti", Outward: "applicazione o richiesta → elementi impatto (tipo: impact)", Inward: ""},
}

// RelationInfo descrive un tipo di relazione per il catalogo delle domande sul grafo.
type RelationInfo struct {
	Key     string `json:"key"`
	Outward string `json:"outward"`
	Inward  string `json:"inward"`
}

// QueryRelations elenca i tipi di relazione del tenant, con i nomi nei due versi.
func (s *Service) QueryRelations(ctx context.Context, tx pgx.Tx) ([]RelationInfo, error) {
	rows, err := tx.Query(ctx, `select key, outward_name, inward_name from relation_types order by key`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[RelationInfo])
}

// relation riconosce il nome di una clausola di relazione; nil se non lo è.
func (b *binder) relation(name string) (*relSpec, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if linkWords[n] {
		return &relSpec{any: true}, nil
	}
	if b.rels == nil {
		rows, err := b.tx.Query(b.ctx, `select id::text, key, lower(outward_name), lower(inward_name) from relation_types`)
		if err != nil {
			return nil, err
		}
		if b.rels, err = pgx.CollectRows(rows, pgx.RowToStructByPos[relName]); err != nil {
			return nil, err
		}
		if b.rels == nil {
			b.rels = []relName{}
		}
	}
	sp := strings.ReplaceAll(n, "_", " ")
	rs := &relSpec{}
	for _, r := range b.rels {
		if n == r.Key || n == r.Out || sp == r.Out {
			rs.out = append(rs.out, r.ID)
		}
		if n == r.In || sp == r.In {
			rs.in = append(rs.in, r.ID)
		}
	}
	if len(rs.out)+len(rs.in) == 0 {
		if v, ok := impactRels[strings.ReplaceAll(n, " ", "_")]; ok {
			return &relSpec{virt: v}, nil
		}
		return nil, nil
	}
	return rs, nil
}

// subAllowed: una sottoquery vale solo per i campi che puntano a elementi.
func (b *binder) subAllowed(f *qfield, c *QClause) error {
	ok := (f.sys != nil && f.sys.kind == qkElement) || (f.mod != nil && f.mod.Kind == "ref" && f.mod.RefType != "") ||
		(f.custom != nil && f.custom.qkind() == qkElement)
	for _, v := range c.Values {
		if v.Op == "sub" && !ok {
			return b.err(v.Pos, v.End, "«%s» non accetta una sottoquery: valgono collegata, i tipi di relazione e i campi che puntano a elementi (genitore, applicazione…)", c.Name)
		}
	}
	return nil
}

// planWhere sono le condizioni di un piano su «e»: visibilità, clausole, id già risolti, chiave
// e testo libero valutato riga per riga.
func planWhere(sb *element.Sqlb, pl *plan, actor core.Actor, ids []string, mode textMode) []string {
	where := element.VisibleWhere(sb, "e", actor, pl.scope)
	for i := range pl.conds {
		where = append(where, pl.conds[i].pred(sb))
	}
	if ids != nil {
		where = append(where, "e.id = any("+sb.Arg(ids)+"::uuid[])")
	}
	switch {
	case pl.key != nil:
		where = append(where, "e.id = element_ref_id("+sb.Arg(pl.key.ref)+")")
	case mode == textWalk:
		where = append(where, textPred(sb, pl.text, pl.prefix))
	}
	return where
}

// subIDs risolve la sottoquery di un valore negli elementi che la persona può leggere: gli id
// fino a SubqueryMaxIDs, oltre la sottoquery annidata (inSQL). Quella ha le stesse condizioni
// (planWhere con l'attore: visibilità, spazi riservati, clausole, testo), quindi la visibilità
// non si allarga.
func (b *binder) subIDs(v QValue) (subRef, error) {
	pl, err := b.bind(v.Sub)
	if err != nil {
		return subRef{}, err
	}
	ids, err := pl.resolve(b.ctx, b.tx)
	if errors.Is(err, errNoMatch) {
		return subRef{ids: []string{}}, nil
	}
	if err != nil {
		return subRef{}, err
	}
	mode, err := b.svc.textStrategy(b.ctx, b.tx, pl, true)
	if err != nil {
		return subRef{}, err
	}
	if mode.ids != nil {
		if ids = intersect(ids, mode.ids); len(ids) == 0 {
			return subRef{ids: []string{}}, nil
		}
	}
	actor := b.actor
	nested := func(sb *element.Sqlb) string { return strings.Join(planWhere(sb, pl, actor, ids, mode.mode), " and ") }
	if SubqueryMaxIDs <= 0 {
		return subRef{sql: nested}, nil
	}
	sb := &element.Sqlb{}
	sql := "select e.id::text" + visibility.ElementFrom + " where " + strings.Join(planWhere(sb, pl, actor, ids, mode.mode), " and ") +
		" limit " + sb.Arg(SubqueryMaxIDs+1)
	rows, err := b.tx.Query(b.ctx, sql, sb.ExecArgs()...)
	if err != nil {
		return subRef{}, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return subRef{}, err
	}
	if len(out) > SubqueryMaxIDs {
		return subRef{sql: nested}, nil
	}
	if out == nil {
		out = []string{}
	}
	return subRef{ids: out}, nil
}

// visibleIDs tiene degli id solo quelli che la persona può leggere.
func (b *binder) visibleIDs(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return ids, nil
	}
	sc, err := b.spaceScope()
	if err != nil {
		return nil, err
	}
	sb := &element.Sqlb{}
	where := append(element.VisibleWhere(sb, "e", b.actor, sc), "e.id = any("+sb.Arg(ids)+"::uuid[])")
	rows, err := b.tx.Query(b.ctx, "select e.id::text from elements e where "+strings.Join(where, " and "), sb.Args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// relEnd è un verso della relazione: la colonna dell'elemento, quella dell'altro estremo e i tipi.
// table: la tabella (alias «r»), vuota = relations.
type relEnd struct {
	table       string
	self, other string
	types       []string
}

func (e relEnd) from() string {
	if e.table != "" {
		return e.table + " r"
	}
	return "relations r"
}

func (rs *relSpec) ends() []relEnd {
	if rs.virt != nil {
		return rs.virt
	}
	if rs.any {
		return []relEnd{{self: "r.source_id", other: "r.target_id"}, {self: "r.target_id", other: "r.source_id"}}
	}
	var out []relEnd
	if len(rs.out) > 0 {
		out = append(out, relEnd{self: "r.source_id", other: "r.target_id", types: rs.out})
	}
	if len(rs.in) > 0 {
		out = append(out, relEnd{self: "r.target_id", other: "r.source_id", types: rs.in})
	}
	return out
}

func (e relEnd) typeSQL(sb *element.Sqlb) string {
	if len(e.types) == 0 {
		return ""
	}
	return " and r.type_id = any(" + sb.Arg(e.types) + "::uuid[])"
}

// relEqIDs risolve una chiave (o un codice del catalogo di architettura) negli id degli
// elementi leggibili; segnala la chiave malformata o l'elemento inesistente.
func (b *binder) relEqIDs(c *QClause, v QValue) ([]string, error) {
	one := QClause{Name: c.Name, Values: []QValue{v}}
	got, matched, _, err := b.elementRefs(&one, &qfield{}, "", false)
	if err != nil {
		return nil, err
	}
	if matched[0] {
		if got, err = b.visibleIDs(got); err != nil {
			return nil, err
		}
	}
	if len(got) == 0 {
		// Un codice del catalogo di architettura (APP-MOB) vale come la chiave dell'elemento.
		if id := b.svc.CatalogCodeID(b.ctx, b.tx, refKey(v)); id != "" {
			if got, err = b.visibleIDs([]string{id}); err != nil {
				return nil, err
			}
		}
	}
	if len(got) == 0 {
		if k := refKey(v); !visibility.KeyRe.MatchString(k) && !config.UuidRe.MatchString(k) && b.svc.CatalogCodeID(b.ctx, b.tx, k) == "" {
			return nil, b.err(v.Pos, v.End, "«%s» non è una chiave: scrivi ad esempio DEM-12, oppure una sottoquery come (tipo: risk)", v.A)
		}
		return nil, b.err(v.Pos, v.End, "elemento «%s» inesistente", v.A)
	}
	return got, nil
}

// relValues sono i valori validati di una clausola di relazione.
type relValues struct {
	ids                    []string
	subs                   []subSQL
	hasIDs, present, empty bool
}

// relationValues valida i valori della clausola: chiavi, sottoquery, «presente», «vuoto».
func (b *binder) relationValues(c *QClause) (relValues, error) {
	var rv relValues
	for _, v := range c.Values {
		switch v.Op {
		case "sub":
			got, err := b.subIDs(v)
			if err != nil {
				return rv, err
			}
			rv.ids, rv.hasIDs = append(rv.ids, got.ids...), true
			if got.sql != nil {
				rv.subs = append(rv.subs, got.sql)
			}
		case "empty":
			rv.empty = true
		case "present":
			rv.present = true
		case "eq":
			got, err := b.relEqIDs(c, v)
			if err != nil {
				return rv, err
			}
			rv.ids, rv.hasIDs = append(rv.ids, got...), true
		default:
			return rv, b.err(v.Pos, v.End, "per «%s» indica chiavi, una sottoquery tra parentesi, «presente» o «vuoto»", c.Name)
		}
	}
	rv.ids = uniq(rv.ids)
	return rv, nil
}

// bindRelation: elementi collegati (nel verso e con i tipi della relazione) a uno degli
// elementi indicati (chiavi o sottoquery), oppure con o senza collegamenti («presente», «vuoto»).
func (b *binder) bindRelation(pl *plan, rs *relSpec, c *QClause) (cond, error) {
	rv, err := b.relationValues(c)
	if err != nil {
		return cond{}, err
	}
	ids, subs := rv.ids, rv.subs
	hasIDs, present, empty := rv.hasIDs, rv.present, rv.empty
	sc, err := b.spaceScope()
	if err != nil {
		return cond{}, err
	}
	actor := b.actor
	ends := rs.ends()
	// any: c'è un collegamento verso uno degli id o degli elementi delle sottoquery annidate;
	// visible: verso un elemento leggibile.
	toIDs := func(sb *element.Sqlb) string {
		var ors []string
		for _, e := range ends {
			ors = append(ors, "exists (select 1 from "+e.from()+" where r.tenant_id = e.tenant_id and "+e.self+" = e.id"+e.typeSQL(sb)+
				" and "+inSQL(sb, e.other, ids, subs)+" offset 0)")
		}
		return "(" + strings.Join(ors, " or ") + ")"
	}
	toVisible := func(sb *element.Sqlb) string {
		var ors []string
		for _, e := range ends {
			ors = append(ors, "exists (select 1 from "+e.from()+" join elements o on o.tenant_id = r.tenant_id and o.id = "+e.other+
				" where r.tenant_id = e.tenant_id and "+e.self+" = e.id"+e.typeSQL(sb)+" and "+strings.Join(element.VisibleWhere(sb, "o", actor, sc), " and ")+" offset 0)")
		}
		return "(" + strings.Join(ors, " or ") + ")"
	}
	cd := cond{pred: func(sb *element.Sqlb) string {
		return sb.Row(func() string {
			var ors []string
			if hasIDs {
				ors = append(ors, toIDs(sb))
			}
			if present {
				ors = append(ors, toVisible(sb))
			}
			if empty {
				ors = append(ors, "not "+toVisible(sb))
			}
			if len(ors) == 1 {
				return ors[0]
			}
			return "(" + strings.Join(ors, " or ") + ")"
		})
	}}
	if !empty {
		// Gli elementi candidati si risolvono dagli indici delle relazioni (un superinsieme va bene).
		// Con una sottoquery annidata (più di SubqueryMaxIDs elementi) si contano gli elementi
		// distinti (un impatto o una relazione per riga ripeterebbero lo stesso elemento e
		// farebbero sembrare densa una condizione selettiva) e (benchmark.md, 2026-12-01):
		//   - se la query esterna ha un tipo, come per «presente» si prendono tutti gli elementi con
		//     una relazione del tipo, letti in ordine dall'indice: la pagina si fa poi scorrendo
		//     l'indice del tipo con il predicato riga per riga (5-40 ms su 300.000 elementi, contro
		//     60-300 ms per unire relazioni e sottoquery);
		//   - senza tipo quello scorrimento leggerebbe tutti gli elementi quando i risultati sono
		//     pochi (1 s su 300.000), quindi la relazione si unisce alla sottoquery (inSQL, sb.set).
		cd.res = func(sb *element.Sqlb) string {
			var parts []string
			for _, e := range ends {
				sel, where := "select ", "true"
				if len(subs) > 0 {
					sel = "select distinct "
				}
				if hasIDs && !present && (len(subs) == 0 || pl.ftsTypes == nil) {
					where = inSQL(sb, e.other, ids, subs)
				}
				parts = append(parts, sel+e.self+" from "+e.from()+" where "+where+e.typeSQL(sb))
			}
			return strings.Join(parts, " union all ")
		}
	}
	return cd, nil
}

// VisibleElementIDs applica in blocco gli stessi vincoli di visibilità della ricerca.
// Evita interrogazioni separate per ogni applicazione di un catalogo esteso.
func (s *Service) VisibleElementIDs(ctx context.Context, tx pgx.Tx, actor core.Actor, ids []string) ([]string, error) {
	b := &binder{ctx: ctx, tx: tx, actor: actor, svc: s}
	return b.visibleIDs(ids)
}
