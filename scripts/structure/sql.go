package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// La misura conta i punti in cui si passa il testo al driver, anche se arriva
// da una costante, da un parametro o da una funzione. Una chiamata vale sempre
// uno, anche con più istruzioni nella stringa o più chiamate sulla stessa riga.
// Per i lotti conta Queue. SendBatch e la lettura dei risultati non aggiungono SQL.
func sqlCalls(file *ast.File) int {
	return countCalls(file, nil)
}

func countCalls(file *ast.File, record func(string, ast.Expr)) int {
	count := 0
	for node := range ast.Preorder(file) {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			continue
		}
		method, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if ok && takesSQL(file, method, len(call.Args)) {
			count++
			if record != nil {
				i := 1
				if method.Sel.Name == "Queue" {
					i = 0
				}
				record(method.Sel.Name, call.Args[i])
			}
		}
	}
	return count
}

// Il criterio è sintattico e segue le firme di pgx e pgconn. I primi due
// argomenti delle chiamate ordinarie sono contesto e testo. URL.Query e i
// metodi di lettura o callback di un lotto hanno al massimo un argomento.
func takesSQL(file *ast.File, method *ast.SelectorExpr, args int) bool {
	switch method.Sel.Name {
	case "Exec", "Query", "QueryRow", "ExecContext", "QueryContext", "QueryRowContext":
		return args >= 2
	case "Queue":
		return args >= 1 && sqlReceiver(file, method.X, "Batch")
	case "Prepare":
		// Prepare dei calendari è senza argomenti. Gli strumenti AI e la
		// preparazione dei test ne prendono quattro, come pgconn.PgConn.
		return args == 3 || args == 4 && sqlReceiver(file, method.X, "PgConn")
	case "PrepareContext":
		return args == 2
	case "CopyFrom", "CopyTo", "SendPrepare":
		// pgconn accetta il testo del COPY. Il CopyFrom di pgx prende
		// quattro argomenti, con tabella e colonne passate separatamente.
		return args == 3
	case "ExecParams":
		return args == 5 || args == 6
	case "SendQueryParams":
		return args == 5
	}
	return false
}

// Per i nomi ambigui si cerca il tipo del ricevente nelle dichiarazioni
// esplicite del file. Non serve compilare il pacchetto o risolvere gli import.
// Un alias assegnato altrove o un campo dichiarato in un altro file può sfuggire.
func sqlReceiver(file *ast.File, receiver ast.Expr, kind string) bool {
	if sqlType(receiver, kind) {
		return true
	}
	var name string
	switch x := ast.Unparen(receiver).(type) {
	case *ast.Ident:
		name = x.Name
	case *ast.SelectorExpr:
		name = x.Sel.Name
	default:
		return false
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && (receiver.Pos() < fn.Pos() || receiver.Pos() > fn.End()) {
			continue
		}
		for node := range ast.Preorder(decl) {
			if declaresSQLType(node, name, kind) {
				return true
			}
		}
	}
	return false
}

func declaresSQLType(node ast.Node, name, kind string) bool {
	switch d := node.(type) {
	case *ast.Field:
		for _, id := range d.Names {
			if id.Name == name && sqlType(d.Type, kind) {
				return true
			}
		}
	case *ast.ValueSpec:
		for i, id := range d.Names {
			if id.Name == name && (sqlType(d.Type, kind) || i < len(d.Values) && sqlType(d.Values[i], kind)) {
				return true
			}
		}
	case *ast.AssignStmt:
		for i, lhs := range d.Lhs {
			if isIdent(lhs, name) && i < len(d.Rhs) && sqlType(d.Rhs[i], kind) {
				return true
			}
		}
	}
	return false
}

func sqlType(expr ast.Expr, kind string) bool {
	switch x := ast.Unparen(expr).(type) {
	case *ast.UnaryExpr:
		return sqlType(x.X, kind)
	case *ast.StarExpr:
		return sqlType(x.X, kind)
	case *ast.CompositeLit:
		return sqlType(x.Type, kind)
	case *ast.CallExpr:
		if isIdent(x.Fun, "new") && len(x.Args) == 1 {
			return sqlType(x.Args[0], kind)
		}
		return sqlType(x.Fun, kind)
	case *ast.SelectorExpr:
		return x.Sel.Name == kind
	}
	return false
}

// Il massimo per pacchetto da solo consentirebbe di sostituire una query con
// un'altra. Il confronto con Git conserva anche il testo passato al driver: le
// costanti si sostituiscono con il loro valore e gli spazi non contano, così una
// query spostata in un'altra funzione, rientrata diversamente o con la costante
// rinominata resta la stessa, mentre una costante dal contenuto cambiato è una
// query nuova. Di una variabile si vede il nome e non il testo calcolato a tempo
// di esecuzione.
type sqlUse struct{ pkg, method, expression string }
type sqlInventory map[sqlUse][]string

// sqlSource è il file da cui leggere il testo di un'espressione.
type sqlSource struct {
	src  []byte
	base token.Pos
	// Gli import verso i moduli, per nome locale: servono a seguire una
	// costante o una funzione passata in un sottopacchetto.
	modules map[string]string
}

var identifier = regexp.MustCompile(`[\pL_][\pL\pN_]*\.?`)

// canonical toglie da un'espressione ciò che cambia quando una dichiarazione
// passa in un altro pacchetto dello stesso modulo: il qualificatore e la
// maiuscola iniziale che la rende visibile.
func (f sqlSource) canonical(text string) string {
	return identifier.ReplaceAllStringFunc(text, func(word string) string {
		name, qualifier := strings.CutSuffix(word, ".")
		if _, module := f.modules[name]; module && qualifier {
			return ""
		}
		r, n := utf8.DecodeRuneInString(word)
		return string(unicode.ToUpper(r)) + word[n:]
	})
}

func moduleImports(file *ast.File) map[string]string {
	out := map[string]string{}
	for _, imp := range file.Imports {
		literal, err := strconv.Unquote(imp.Path.Value)
		dir, local := strings.CutPrefix(literal, "regia/")
		if err != nil || !local || !strings.HasPrefix(dir, modulesRoot+"/") {
			continue
		}
		name := path.Base(dir)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		out[name] = dir
	}
	return out
}

func (f sqlSource) text(e ast.Expr) string {
	return string(f.src[e.Pos()-f.base : e.End()-f.base])
}

// sqlConst è il valore di una costante con il file in cui è scritta.
type sqlConst struct {
	value ast.Expr
	file  sqlSource
}

// sqlCall è una chiamata in attesa del confronto: le costanti di pacchetto si
// conoscono solo dopo aver letto tutti i file.
type sqlCall struct {
	pkg, method, path string
	text              ast.Expr
	file              sqlSource
	local             map[string]sqlConst
}

func (r *report) handwrittenSQL(file *ast.File, path, pkg string, src []byte) int {
	source := sqlSource{src, file.FileStart, moduleImports(file)}
	if r.sqlConsts == nil {
		r.sqlConsts = map[string]map[string]sqlConst{}
	}
	if r.sqlConsts[pkg] == nil {
		r.sqlConsts[pkg] = map[string]sqlConst{}
	}
	scopes := map[ast.Decl]map[string]sqlConst{}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok {
			collectConsts(gen, source, r.sqlConsts[pkg])
			continue
		}
		scopes[decl] = localConsts(decl, source)
	}
	return countCalls(file, func(method string, expr ast.Expr) {
		call := sqlCall{pkg: pkg, method: method, path: path, text: expr, file: source}
		for decl, consts := range scopes {
			if decl.Pos() <= expr.Pos() && expr.End() <= decl.End() {
				call.local = consts
			}
		}
		r.sqlCalls = append(r.sqlCalls, call)
	})
}

func collectConsts(gen *ast.GenDecl, source sqlSource, into map[string]sqlConst) {
	if gen.Tok != token.CONST {
		return
	}
	for _, spec := range gen.Specs {
		values := spec.(*ast.ValueSpec)
		for i, name := range values.Names {
			if i < len(values.Values) {
				into[name.Name] = sqlConst{values.Values[i], source}
			}
		}
	}
}

// Una costante dichiarata in un blocco interno vale qui per tutta la funzione:
// basta a riconoscere una query, non a risolvere due costanti locali omonime.
func localConsts(decl ast.Decl, source sqlSource) map[string]sqlConst {
	consts := map[string]sqlConst{}
	ast.Inspect(decl, func(n ast.Node) bool {
		if gen, ok := n.(*ast.GenDecl); ok {
			collectConsts(gen, source, consts)
		}
		return true
	})
	return consts
}

func (r *report) sqlInventory() sqlInventory {
	inv := sqlInventory{}
	for _, c := range r.sqlCalls {
		b := sqlKey{all: r.sqlConsts}
		b.write(c.text, c.file, c.local, r.sqlConsts[c.pkg], 0)
		key := sqlUse{c.pkg, c.method, b.String()}
		inv[key] = append(inv[key], c.path)
	}
	return inv
}

// sqlKey compone il testo di confronto: i letterali uno di seguito all'altro,
// ogni altra espressione fra parentesi uncinate.
type sqlKey struct {
	strings.Builder
	all map[string]map[string]sqlConst
}

func (b *sqlKey) write(e ast.Expr, file sqlSource, local, pkg map[string]sqlConst, depth int) {
	switch x := ast.Unparen(e).(type) {
	case *ast.BasicLit:
		if text, err := strconv.Unquote(x.Value); err == nil && x.Kind == token.STRING {
			b.WriteString(text)
			return
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			b.write(x.X, file, local, pkg, depth)
			b.write(x.Y, file, local, pkg, depth)
			return
		}
	case *ast.CallExpr:
		// In fmt.Sprintf(modello, …) il modello è spesso una costante.
		b.WriteString("‹" + file.canonical(file.text(x.Fun)) + "(")
		for _, arg := range x.Args {
			b.write(arg, file, local, pkg, depth)
			b.WriteString(",")
		}
		b.WriteString(")›")
		return
	case *ast.SelectorExpr:
		// Una costante passata in un sottopacchetto si legge dove sta ora.
		if id, ok := x.X.(*ast.Ident); ok && depth < 8 {
			if consts := b.all[file.modules[id.Name]]; consts != nil {
				if c, ok := consts[x.Sel.Name]; ok {
					b.write(c.value, c.file, nil, consts, depth+1)
					return
				}
			}
		}
	case *ast.Ident:
		// Il limite ferma una costante che per errore rimanda a sé stessa.
		if c, ok := local[x.Name]; ok && depth < 8 {
			b.write(c.value, c.file, local, pkg, depth+1)
			return
		}
		if c, ok := pkg[x.Name]; ok && depth < 8 {
			b.write(c.value, c.file, nil, pkg, depth+1)
			return
		}
	}
	b.WriteString("‹" + file.canonical(file.text(e)) + "›")
}

func (b *sqlKey) String() string {
	return strings.Join(strings.Fields(b.Builder.String()), " ")
}

// rehomed attribuisce le chiamate dei pacchetti nati da una divisione al
// pacchetto d'origine: lì erano prima, e lì si confrontano.
func (current sqlInventory) rehomed(f family) sqlInventory {
	if len(f) == 0 {
		return current
	}
	out := sqlInventory{}
	for k, files := range current {
		if from, ok := f[k.pkg]; ok {
			k.pkg = from
		}
		out[k] = append(out[k], files...)
	}
	return out
}

func (current sqlInventory) within(previous sqlInventory) error {
	var added []string
	for k, files := range current {
		if extra := len(files) - len(previous[k]); extra > 0 {
			added = append(added, fmt.Sprintf("%s: %s (+%d)", strings.Join(slices.Compact(files), ", "), k.method, extra))
		}
	}
	if len(added) == 0 {
		return nil
	}
	slices.Sort(added)
	return fmt.Errorf("nuove chiamate SQL testuali, usare sqlc:\n%s", strings.Join(added, "\n"))
}
