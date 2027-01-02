package search

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
)

// Autocompletamento del linguaggio di query: in base alla posizione del cursore propone
// campi, valori (fasi del tipo, opzioni, persone, team, applicazioni, asset, spazi,
// parole come me, oggi, aperta), operatori e ordinamenti. Le letture sono poche e
// limitate (al più qualche decina di righe), per restare sotto i 30 ms.

// Suggestion è una proposta: Insert sostituisce l'intervallo [From, To) della query.
type Suggestion struct {
	Kind   string `json:"kind"` // field | value | keyword | operator | sort | direction
	Label  string `json:"label"`
	Insert string `json:"insert"`
	Detail string `json:"detail,omitempty"`
}

// Suggestions è la risposta dell'autocompletamento. From e To sono in unità UTF-16.
type Suggestions struct {
	From    int          `json:"from"`
	To      int          `json:"to"`
	Context string       `json:"context"` // field | value | sort | direction
	Field   string       `json:"field,omitempty"`
	Items   []Suggestion `json:"items"`
	// Error è il primo errore della query intera (sintassi o significato), da sottolineare.
	Error *QueryError `json:"error,omitempty"`
}

const maxSuggestions = 20

// spot descrive il punto della query in cui si trova il cursore.
type spot struct {
	kind       string
	field      string
	from, to   int      // byte: intervallo da sostituire
	prefix     string   // testo già scritto (senza virgolette né operatore)
	op         string   // operatore già scritto, da conservare
	neg        bool     // "-" davanti al nome del campo
	colonAfter bool     // il nome del campo è già seguito da ":"
	types      []string // tipi indicati nella query, per proporre le loro fasi
}

// locateToken trova il token sotto il cursore (ci) e quello che lo precede (pi), riempiendo
// l'intervallo da sostituire e il prefisso già scritto.
func locateToken(src string, toks []qtok, bpos int, sp *spot) (ci, pi int) {
	ci = -1
	for i, t := range toks {
		if (t.kind == qWord || t.kind == qQuoted) && t.pos < bpos && bpos <= t.end {
			ci = i
			break
		}
	}
	pi = -1
	if ci >= 0 {
		t := toks[ci]
		sp.from, sp.to = t.pos, t.end
		if t.kind == qQuoted {
			end := bpos
			if end > t.pos+1+len(t.text) {
				end = t.pos + 1 + len(t.text)
			}
			sp.prefix = src[t.pos+1 : max(end, t.pos+1)]
		} else {
			sp.prefix = src[t.pos:bpos]
		}
		return ci, ci - 1
	}
	for i, t := range toks {
		if t.end <= bpos {
			pi = i
		}
	}
	return ci, pi
}

// clauseFieldAt risale fino ai due punti della clausola che contiene toks[j]: il nome del campo è il token prima.
func clauseFieldAt(toks []qtok, j int) (string, bool) {
	for ; j >= 0; j-- {
		if toks[j].kind == qColon {
			if j >= 1 && (sortHead(toks, j-1) == 2 || (j >= 2 && sortHead(toks, j-2) == 3)) {
				return "", false
			}
			if j >= 1 && (toks[j-1].kind == qWord || toks[j-1].kind == qQuoted) {
				return strings.TrimPrefix(toks[j-1].text, "-"), true
			}
			return "", false
		}
	}
	return "", false
}

// spotAfter decide che cosa proporre guardando il token toks[pi] prima del cursore.
func spotAfter(toks []qtok, pi int, sp spot) spot {
	p := toks[pi]
	switch {
	case p.kind == qColon:
		if (pi >= 1 && sortHead(toks, pi-1) == 2) || (pi >= 2 && sortHead(toks, pi-2) == 3) {
			sp.kind = "sort"
			return sp
		}
		if f, ok := clauseFieldAt(toks, pi); ok {
			return valueSpot(sp, f)
		}
	case p.kind == qComma, p.kind == qWord && (orWords[strings.ToLower(p.text)] || opOnly[p.text]):
		if f, ok := clauseFieldAt(toks, pi); ok {
			return valueSpot(sp, f)
		}
	case p.kind == qWord || p.kind == qQuoted:
		// Dopo il campo dell'ordinamento si propone la direzione.
		if (pi >= 2 && sortHead(toks, pi-2) == 2) || (pi >= 3 && sortHead(toks, pi-3) == 3) {
			sp.kind = "direction"
			return sp
		}
	}
	return fieldSpot(sp)
}

func locate(src string, toks []qtok, bpos int) spot {
	sp := spot{kind: "field", from: bpos, to: bpos}
	ci, pi := locateToken(src, toks, bpos, &sp)
	// Nome di campo già seguito da ":": si corregge il nome.
	if ci >= 0 && ci+1 < len(toks) && toks[ci+1].kind == qColon && sortHead(toks, ci) == 0 {
		sp.colonAfter = true
		return fieldSpot(sp)
	}
	if pi < 0 {
		return fieldSpot(sp)
	}
	return spotAfter(toks, pi, sp)
}

func fieldSpot(sp spot) spot {
	sp.kind = "field"
	if strings.HasPrefix(sp.prefix, "-") {
		sp.neg, sp.prefix = true, sp.prefix[1:]
	}
	return sp
}

func valueSpot(sp spot, field string) spot {
	sp.kind, sp.field = "value", field
	for _, op := range []string{">=", "<=", ">", "<", "="} {
		if strings.HasPrefix(sp.prefix, op) {
			sp.op, sp.prefix = op, sp.prefix[len(op):]
			break
		}
	}
	if k := strings.Index(sp.prefix, ".."); k >= 0 {
		sp.op += sp.prefix[:k+2]
		sp.prefix = sp.prefix[k+2:]
	}
	return sp
}

// suggestTokens scomponi la query; dentro una sottoquery «( … )» si propone come in una
// query a sé (stesse posizioni).
func suggestTokens(src string, bpos int) []qtok {
	toks, _ := lexQuery(src, true)
	for found := true; found; {
		found = false
		for _, t := range toks {
			if t.kind == qSub && t.in0 <= bpos && bpos <= t.in1 {
				from, to := t.in0, t.in1
				toks, _ = lexRange(src, from, to, true)
				found = true
				break
			}
		}
	}
	return toks
}

// queryTypes raccoglie i tipi indicati nella query, per proporre le loro fasi.
func queryTypes(cat *catalog, src string, toks []qtok) []string {
	types := []string{}
	if tq, _ := parseToks(src, toks, true, 0); tq != nil {
		for _, c := range tq.Clauses {
			if f := cat.lookup(c.Name); f != nil && f.sys != nil && f.sys.kind == qkType && !c.Negated {
				types = append(types, lowerAll(c.Values)...)
			}
		}
	}
	return types
}

// suggestSortFields propone i campi ordinabili che iniziano con il prefisso.
func suggestSortFields(cat *catalog, sp spot) []Suggestion {
	var items []Suggestion
	p := strings.ToLower(sp.prefix)
	for _, f := range cat.fields {
		if f.sortable() {
			if n := firstName(f, p); n != "" {
				items = append(items, Suggestion{Kind: "sort", Label: n, Insert: n, Detail: f.label})
			}
		}
	}
	return items
}

// suggestDirections propone asc e desc secondo il prefisso.
func suggestDirections(sp spot) []Suggestion {
	var items []Suggestion
	for _, d := range []Suggestion{{Kind: "direction", Label: "asc", Insert: "asc", Detail: "crescente"}, {Kind: "direction", Label: "desc", Insert: "desc", Detail: "decrescente"}} {
		if strings.HasPrefix(d.Label, strings.ToLower(sp.prefix)) {
			items = append(items, d)
		}
	}
	return items
}

// Suggest propone i completamenti per la query src con il cursore in pos (unità UTF-16).
func (s *Service) Suggest(ctx context.Context, tx pgx.Tx, actor core.Actor, src string, pos int) (*Suggestions, error) {
	if n := u16(src, len(src)); pos < 0 || pos > n {
		pos = n
	}
	bpos := fromU16(src, pos)
	toks := suggestTokens(src, bpos)
	cat, err := s.catalog(ctx, tx)
	if err != nil {
		return nil, err
	}
	sp := locate(src, toks, bpos)
	sp.types = queryTypes(cat, src, toks)
	out := &Suggestions{From: u16(src, sp.from), To: u16(src, sp.to), Context: sp.kind, Items: []Suggestion{}}
	switch sp.kind {
	case "field":
		out.Items = suggestFields(cat, sp)
	case "sort":
		out.Items = append(out.Items, suggestSortFields(cat, sp)...)
	case "direction":
		out.Items = append(out.Items, suggestDirections(sp)...)
	case "value":
		if f := cat.lookup(sp.field); f != nil {
			out.Field = f.name
			if out.Items, err = s.suggestValues(ctx, tx, actor, f, sp); err != nil {
				return nil, err
			}
		}
	}
	finish(src, sp, out)
	// Errore della query intera: per ultimo, perché un errore SQL interromperebbe la transazione.
	if out.Error, err = s.validate(ctx, tx, actor, src); err != nil {
		return nil, err
	}
	return out, nil
}

// finish completa i testi da inserire: operatore già scritto, spazio dopo il frammento.
func finish(src string, sp spot, out *Suggestions) {
	// I campi si elencano tutti (sono qualche decina); i valori al massimo maxSuggestions.
	if len(out.Items) > maxSuggestions && sp.kind != "field" && sp.kind != "sort" {
		out.Items = out.Items[:maxSuggestions]
	}
	next := byte(0)
	if sp.to < len(src) {
		next = src[sp.to]
	}
	lead := ""
	if sp.kind == "value" && sp.from == sp.to && sp.from > 0 && (src[sp.from-1] == ':' || src[sp.from-1] == ',') {
		lead = " "
	}
	for i := range out.Items {
		it := &out.Items[i]
		switch {
		case it.Kind == "field" && sp.colonAfter:
		case it.Kind == "operator":
			it.Insert = lead + it.Insert
			continue
		case it.Kind == "value" || it.Kind == "keyword":
			it.Insert = lead + sp.op + it.Insert
		}
		if !strings.HasSuffix(it.Insert, " ") && !sp.colonAfter && next != ' ' && next != ',' {
			it.Insert += " "
		}
	}
}

// validate restituisce il primo errore della query, se c'è.
func (s *Service) validate(ctx context.Context, tx pgx.Tx, actor core.Actor, src string) (*QueryError, error) {
	q, err := Parse(src)
	if err == nil {
		_, err = s.plan(ctx, tx, actor, q)
	}
	var qe *QueryError
	var ve *core.ValidationError
	switch {
	case err == nil:
		return nil, nil
	case errors.As(err, &qe):
		return qe, nil
	case errors.As(err, &ve):
		return &QueryError{Msg: ve.Msg, Pos: 0, End: u16(src, len(src))}, nil
	}
	return nil, err
}

// firstName è il primo nome del campo che inizia con il prefisso ("" = nessuno).
func firstName(f *qfield, p string) string {
	for _, n := range f.names {
		if strings.HasPrefix(n, p) {
			return n
		}
	}
	return ""
}

// fieldInsert è il testo da inserire per un campo: due punti se non ci sono già, «-» se negato.
func fieldInsert(name string, sp spot) string {
	ins := name
	if !sp.colonAfter {
		ins += ": "
	}
	if sp.neg {
		ins = "-" + ins
	}
	return ins
}

func suggestFields(cat *catalog, sp spot) []Suggestion {
	p := strings.ToLower(sp.prefix)
	var out []Suggestion
	for _, f := range cat.fields {
		n := firstName(f, p)
		if n == "" {
			continue
		}
		out = append(out, Suggestion{Kind: "field", Label: n, Insert: fieldInsert(n, sp), Detail: f.label})
	}
	// La relazione generica (query_rel.go): i tipi di relazione si scrivono per nome.
	if strings.HasPrefix("collegata", p) {
		out = append(out, Suggestion{Kind: "field", Label: "collegata", Insert: fieldInsert("collegata", sp), Detail: "Collegata a elementi: chiavi o sottoquery, es. collegata: (tipo: risk fase: aperta)"})
	}
	// Le relazioni dagli impatti (query_rel.go), quando si comincia a scriverle.
	for _, r := range ImpactRelations {
		if p == "" || !strings.HasPrefix(r.Key, p) {
			continue
		}
		out = append(out, Suggestion{Kind: "field", Label: r.Key, Insert: fieldInsert(r.Key, sp), Detail: "Dagli impatti: " + r.Outward})
	}
	if !sp.neg && !sp.colonAfter && p != "" && (strings.HasPrefix("ordina per", p) || strings.HasPrefix("sort by", p)) {
		out = append([]Suggestion{{Kind: "sort", Label: "ordina per", Insert: "ordina per: ", Detail: "Ordinamento dei risultati"}}, out...)
	} else if p == "" && !sp.neg && !sp.colonAfter {
		out = append(out, Suggestion{Kind: "sort", Label: "ordina per", Insert: "ordina per: ", Detail: "Ordinamento dei risultati"})
	}
	return out
}

var categoryNames = map[string]string{"todo": "da fare", "in_progress": "in corso", "done": "conclusa", "cancelled": "annullata"}

func likePrefix(p string) (string, string) {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	e := r.Replace(p)
	return e + "%", "% " + e + "%"
}

// quoteValue scrive un nome come valore. Tra virgolette va anche un nome che da solo sarebbe una parola del
// linguaggio: la fase «Chiusa» senza virgolette vale «conclusa o annullata», l'opzione «Nessuno» vale «vuoto».
func quoteValue(v string) string {
	if v == "" || strings.ContainsAny(v, " \t,:\"") || reservedValue(v) {
		return `"` + strings.ReplaceAll(v, `"`, "") + `"`
	}
	return v
}

// reservedValue dice se il testo, senza virgolette, non verrebbe letto come un nome.
func reservedValue(v string) bool {
	lv := strings.ToLower(v)
	return emptyWords[lv] || qPresentWords[lv] || orWords[lv] || openWords[lv] || closedWords[lv] || meWords[lv] ||
		strings.Contains(v, "..") || strings.ContainsAny(v[:1], "<>=(")
}
