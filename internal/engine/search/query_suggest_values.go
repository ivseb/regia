package search

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
)

// valueSuggester raccoglie i suggerimenti di valore per un campo: il prefisso già scritto,
// la transazione per le letture e l'elenco che cresce.
type valueSuggester struct {
	ctx    context.Context
	tx     pgx.Tx
	sp     spot
	p      string // prefisso in minuscolo
	l1, l2 string // modelli «like» per prefisso di parola
	out    []Suggestion
}

// match dice se una delle etichette inizia (o ha una parola che inizia) con il prefisso.
func (v *valueSuggester) match(xs ...string) bool {
	if v.p == "" {
		return true
	}
	for _, x := range xs {
		lx := strings.ToLower(x)
		if strings.HasPrefix(lx, v.p) || strings.Contains(lx, " "+v.p) {
			return true
		}
	}
	return false
}

// add aggiunge il suggerimento se corrisponde al prefisso.
func (v *valueSuggester) add(kind, label, insert, detail string, also ...string) {
	if v.match(append([]string{label}, also...)...) {
		v.out = append(v.out, Suggestion{Kind: kind, Label: label, Insert: insert, Detail: detail})
	}
}

// rowsOf legge coppie di testi da una query.
func (v *valueSuggester) rowsOf(sql string, args ...any) ([][2]string, error) {
	rows, err := v.tx.Query(v.ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res [][2]string
	for rows.Next() {
		var a, b string
		if err := rows.Scan(&a, &b); err != nil {
			return nil, err
		}
		res = append(res, [2]string{a, b})
	}
	return res, rows.Err()
}

// addRows aggiunge come valori le righe lette (etichetta, dettaglio), senza filtrarle per prefisso.
func (v *valueSuggester) addRows(rs [][2]string, quote bool) {
	for _, r := range rs {
		ins := r[0]
		if quote {
			ins = quoteValue(r[0])
		}
		v.out = append(v.out, Suggestion{Kind: "value", Label: r[0], Insert: ins, Detail: r[1]})
	}
}

func (v *valueSuggester) dateWords() {
	for _, w := range [][2]string{{"oggi", "il giorno di oggi"}, {"ieri", "il giorno di ieri"}, {"settimana", "da lunedì"}, {"mese", "il mese in corso"},
		{"-7g", "ultimi 7 giorni"}, {"-30g", "ultimi 30 giorni"}, {"+7g", "prossimi 7 giorni"}, {"+30g", "prossimi 30 giorni"}} {
		v.add("keyword", w[0], w[0], w[1])
	}
}

func (v *valueSuggester) operators(date bool) {
	if v.p != "" || v.sp.op != "" {
		return
	}
	after, before := "maggiore di", "minore di"
	if date {
		after, before = "dopo", "prima di"
	}
	for _, o := range [][2]string{{">", after}, {"<", before}, {">=", after + " o uguale"}, {"<=", before + " o uguale"}} {
		v.out = append(v.out, Suggestion{Kind: "operator", Label: o[0], Insert: o[0], Detail: o[1]})
	}
}

// members propone «me» e le persone attive che corrispondono al prefisso; le righe lette
// restano aggiunte anche se la lettura si interrompe con un errore.
func (v *valueSuggester) members() error {
	if !(v.sp.op != "") {
		v.add("keyword", "me", "me", "tu")
	}
	rs, err := v.rowsOf(`select display_name, case member_type when 'requester' then 'richiedente' else 'persona' end from members
			where status = 'active' and (display_name ilike $1 or display_name ilike $2) order by display_name limit 10`, v.l1, v.l2)
	v.addRows(rs, true)
	return err
}

// elementsRows legge gli elementi (chiave, titolo) e li propone come valori, senza filtro per prefisso.
func (v *valueSuggester) elementsRows(sql string, args ...any) error {
	rs, err := v.rowsOf(sql, args...)
	if err == nil {
		v.addRows(rs, false)
	}
	return err
}

// custom propone i valori di un campo personalizzato.
func (v *valueSuggester) custom(cf *customField) error {
	var err error
	switch cf.qkind() {
	case qkEnum:
		var rs [][2]string
		if rs, err = v.rowsOf(`select name, '' from options where option_set_id = $1 and not archived order by ordinal, lower(name)`, *cf.OptionSetID); err == nil {
			for _, r := range rs {
				v.add("value", r[0], quoteValue(r[0]), cf.Name)
			}
		}
	case qkMember:
		err = v.members()
	case qkGroup:
		var rs [][2]string
		if rs, err = v.rowsOf(`select name, '' from groups where name ilike $1 or name ilike $2 order by lower(name) limit 10`, v.l1, v.l2); err == nil {
			for _, r := range rs {
				v.add("value", r[0], quoteValue(r[0]), "gruppo")
			}
		}
	case qkElement:
		err = v.elementsRows(`select k, title from (
					select e.ref as k, e.title from elements e
					join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
					join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
					where (cardinality($3::text[]) = 0 or t.key = any($3)) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
					order by e.updated_at desc limit case when $1 = '%' then 500 else 5000 end) x
				where $1 = '%' or title ilike $1 or title ilike $2 or k ilike $1 order by title limit 10`, v.l1, v.l2, append([]string{}, cf.Settings.Types...))
	case qkBool:
		v.add("value", "sì", "sì", "")
		v.add("value", "no", "no", "")
	case qkDate:
		v.dateWords()
		v.operators(true)
	case qkNumber:
		v.operators(false)
	}
	return err
}

// module propone i valori di un campo di modulo.
func (v *valueSuggester) module(mf *core.QueryField) error {
	switch {
	case mf.Kind == "date":
		v.dateWords()
		v.operators(true)
	case mf.Suggest != "":
		rs, err := v.rowsOf(mf.Suggest, v.l1, 10)
		if err == nil {
			v.addRows(rs, true)
		}
		return err
	case mf.RefType != "":
		// Tra gli elementi del tipo aggiornati di recente, di più quando si cerca un nome (lettura limitata anche con 1M elementi).
		return v.elementsRows(`select k, title from (
					select e.ref as k, e.title from elements e
					join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
					where e.type_id = (select id from element_types where key = $1) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
					order by e.updated_at desc limit case when $2 = '%' then 500 else 5000 end) x
				where $2 = '%' or title ilike $2 or title ilike $3 or k ilike $2 order by title limit 10`, mf.RefType, v.l1, v.l2)
	}
	return nil
}

// system propone i valori di un campo di sistema.
func (v *valueSuggester) system(sf *sysField) error {
	var err error
	switch sf.kind {
	case qkType:
		var rs [][2]string
		if rs, err = v.rowsOf(`select key, name from element_types order by name`); err == nil {
			for _, r := range rs {
				v.add("value", r[0], r[0], r[1], r[1])
			}
		}
	case qkState:
		err = v.states()
	case qkSpace:
		var rs [][2]string
		if rs, err = v.rowsOf(`select key, name from spaces where not archived order by key`); err == nil {
			for _, r := range rs {
				v.add("value", r[0], r[0], r[1], r[1])
			}
		}
	case qkMember, qkWatch:
		err = v.members()
	case qkDate:
		v.dateWords()
		v.operators(true)
	case qkNumber, qkKey:
		v.operators(false)
	}
	return err
}

// states propone aperta/chiusa e le fasi dei tipi indicati nella query.
func (v *valueSuggester) states() error {
	v.add("keyword", "aperta", "aperta", "non conclusa")
	v.add("keyword", "chiusa", "chiusa", "conclusa o annullata")
	rs, err := v.rowsOf(`select name, category from (
					select distinct on (lower(o.name)) o.name, coalesce(o.category, '') as category, o.ordinal from options o
					join option_sets os on os.tenant_id = o.tenant_id and os.id = o.option_set_id
					where os.kind = 'state' and not o.archived
					  and (cardinality($1::text[]) = 0 or o.option_set_id in (select state_set_id from element_types where key = any($1) or lower(name) = any($1)))
					order by lower(o.name), o.ordinal) x
				order by ordinal, lower(name)`, v.sp.types)
	if err == nil {
		for _, r := range rs {
			v.add("value", r[0], quoteValue(r[0]), categoryNames[r[1]])
		}
	}
	return err
}

func (s *Service) suggestValues(ctx context.Context, tx pgx.Tx, actor core.Actor, f *qfield, sp spot) ([]Suggestion, error) {
	l1, l2 := likePrefix(sp.prefix)
	v := &valueSuggester{ctx: ctx, tx: tx, sp: sp, p: strings.ToLower(sp.prefix), l1: l1, l2: l2}
	var err error
	switch {
	case f.custom != nil:
		err = v.custom(f.custom)
	case f.mod != nil:
		err = v.module(f.mod)
	default:
		err = v.system(f.sys)
	}
	if err != nil {
		return nil, err
	}
	if f.nullable() && sp.op == "" && !(f.sys != nil && f.sys.kind == qkWatch) {
		v.add("keyword", "vuoto", "vuoto", "senza valore")
		v.add("keyword", "presente", "presente", "con un valore qualsiasi")
	}
	return v.out, nil
}
