package main

import (
	"go/ast"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const apiRoot = "internal/api"

type declaration struct {
	file, symbol, forward string
	maps                  int
}

type inventory struct {
	files        map[string]string
	declarations map[string][]declaration
}

func (inv *inventory) collect(file string, src *ast.File) {
	if !strings.HasPrefix(file, apiRoot+"/") {
		return
	}
	if inv.files == nil {
		inv.files = map[string]string{}
		inv.declarations = map[string][]declaration{}
	}
	name := path.Base(file)
	if _, found := inv.files[name]; found {
		inv.files[name] = ""
	} else {
		inv.files[name] = file
	}
	for _, decl := range src.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			inv.record("func", file, functionName(d), d, src)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					inv.record("type", file, s.Name.Name, s, src)
				case *ast.ValueSpec:
					// Una dichiarazione multipla non può cedere le stesse mappe più volte.
					if len(s.Names) == 1 {
						inv.record(d.Tok.String(), file, s.Names[0].Name, s, src)
					}
				}
			}
		}
	}
}

// Il nome può acquisire la maiuscola per essere visibile da un altro pacchetto.
// Un gestore può diventare una funzione libera. Per gli altri metodi il tipo
// resta parte dell'identità, salvo lo stato del server condiviso.
func (inv *inventory) record(kind, file, symbol string, node ast.Node, src *ast.File) {
	recv, name, method := strings.Cut(symbol, ".")
	if !method {
		name, recv = symbol, ""
	}
	if recv == "Server" || (recv == "State" && path.Dir(file) == apiRoot+"/shared") {
		recv = ""
	}
	first, n := utf8.DecodeRuneInString(name)
	key := kind + ":" + recv + "." + string(unicode.ToUpper(first)) + name[n:]
	d := declaration{file: file, symbol: symbol, maps: mapCount(node)}
	if path.Dir(file) == apiRoot && !mentionsMap(node) {
		d.forward = directTarget(src, node, symbol)
	}
	inv.declarations[key] = append(inv.declarations[key], d)
}

// Un alias nella facciata non duplica l'implementazione. La destinazione
// deve coincidere con il percorso importato, anche quando si usa un alias.
func directTarget(src *ast.File, node ast.Node, symbol string) string {
	var expr ast.Expr
	switch d := node.(type) {
	case *ast.TypeSpec:
		if !d.Assign.IsValid() || d.TypeParams != nil {
			return ""
		}
		expr = d.Type
	case *ast.FuncDecl:
		expr = delegatedCall(d)
	default:
		return ""
	}
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != symbol || !sel.Sel.IsExported() {
		return ""
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	if fn, ok := node.(*ast.FuncDecl); ok && shadowsImport(fn, id.Name) {
		return ""
	}
	return importedArea(src, id.Name)
}

func importedArea(src *ast.File, alias string) string {
	var target string
	for _, imp := range src.Imports {
		literal, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return ""
		}
		name := path.Base(literal)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name != alias {
			continue
		}
		pkg, local := strings.CutPrefix(literal, "regia/")
		if !local || path.Dir(pkg) != apiRoot || target != "" {
			return ""
		}
		target = pkg
	}
	return target
}

// Anche una chiamata annidata tra gli argomenti aggiungerebbe logica locale.
func delegatedCall(d *ast.FuncDecl) ast.Expr {
	if d.Recv != nil || d.Type.TypeParams != nil || d.Body == nil || len(d.Body.List) != 1 {
		return nil
	}
	ret, ok := d.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return nil
	}
	call, ok := ret.Results[0].(*ast.CallExpr)
	if !ok {
		return nil
	}
	for _, arg := range call.Args {
		if _, ok := arg.(*ast.Ident); !ok {
			return nil
		}
	}
	return call.Fun
}

func shadowsImport(fn *ast.FuncDecl, name string) bool {
	for _, fields := range []*ast.FieldList{fn.Type.Params, fn.Type.Results} {
		if fields == nil {
			continue
		}
		for _, field := range fields.List {
			for _, id := range field.Names {
				if id.Name == name {
					return true
				}
			}
		}
	}
	return false
}

// Si conservano tutti i candidati fino a quando entrambe le versioni sono
// complete. Un terzo omonimo invalida anche una coppia altrimenti ammessa.
func (inv inventory) unique(key string) declaration {
	candidates := inv.declarations[key]
	switch len(candidates) {
	case 1:
		return candidates[0]
	case 2:
		alias, impl := candidates[0], candidates[1]
		if alias.forward == "" {
			alias, impl = impl, alias
		}
		if alias.forward == path.Dir(impl.file) && alias.symbol == impl.symbol {
			return impl
		}
	}
	return declaration{}
}

type transfer struct {
	group, from, to string
	maps            int
}

// Una scissione può distribuire dichiarazioni in più file. Le eccezioni
// seguono ciascuna dichiarazione una volta sola, dalla radice HTTP verso
// un sottopacchetto. Nessun altro strato o limite partecipa al trasferimento.
func (old inventory) transfers(next inventory) []transfer {
	var moves []transfer
	matched := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(old.declarations)) {
		src := old.unique(key)
		dst := next.unique(key)
		if path.Dir(src.file) != apiRoot || dst.file == "" || path.Dir(dst.file) == apiRoot {
			continue
		}
		pkg := path.Dir(dst.file)
		if path.Base(src.file) == path.Base(dst.file) {
			matched[src.file] = true
		}
		// La dichiarazione porta con sé le mappe che aveva: nel pacchetto d'arrivo
		// possono trovarsi in un passo estratto da lei.
		if src.maps > 0 {
			moves = append(moves, transfer{"maps", apiRoot, pkg, src.maps})
		}
		if strings.HasPrefix(key, "func:") {
			moves = append(moves, transfer{"longFunctions", src.file + ":" + src.symbol, dst.file + ":" + dst.symbol, 0})
		}
		moves = append(moves, transfer{"undocumented", apiRoot + "." + src.symbol, pkg + "." + dst.symbol, 0})
	}
	for name, src := range old.files {
		if dst := next.files[name]; matched[src] && dst != "" {
			moves = append(moves, transfer{"longFiles", src, dst, 0})
		}
	}
	return moves
}

// Ogni incremento deve trovare copertura sia nelle dichiarazioni trasferite
// sia nella riduzione della voce di origine. Si applica anche a un registro
// già in parte aggiornato. La verifica ordinaria esige poi la corrispondenza
// esatta tra i massimi salvati e la misura dei sorgenti.
func (l limits) adjusted(target limits, moves []transfer) limits {
	if len(moves) == 0 {
		return l
	}
	out := limits{}
	for group, entries := range l {
		out[group] = maps.Clone(entries)
	}
	for _, m := range moves {
		budget := out[m.group]
		if budget[m.from] <= 0 || target[m.group][m.from] < 0 {
			continue
		}
		n := min(budget[m.from]-target[m.group][m.from], target[m.group][m.to]-budget[m.to])
		if m.group == "maps" {
			n = min(n, m.maps)
		}
		if n > 0 {
			budget[m.from] -= n
			budget[m.to] += n
		}
	}
	return out
}
