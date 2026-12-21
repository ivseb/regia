package main

import (
	"go/ast"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const apiRoot = "internal/api"

type declaration struct {
	file, symbol string
	maps         int
}

type inventory struct {
	files        map[string]string
	declarations map[string]declaration
}

func (inv *inventory) collect(file string, src *ast.File) {
	if !strings.HasPrefix(file, apiRoot+"/") {
		return
	}
	if inv.files == nil {
		inv.files = map[string]string{}
		inv.declarations = map[string]declaration{}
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
			inv.record("func", file, functionName(d), d)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					inv.record("type", file, s.Name.Name, s)
				case *ast.ValueSpec:
					// Una dichiarazione multipla non può cedere le stesse mappe più volte.
					if len(s.Names) == 1 {
						inv.record(d.Tok.String(), file, s.Names[0].Name, s)
					}
				}
			}
		}
	}
}

// Il nome può acquisire la maiuscola per essere visibile da un altro pacchetto.
// Un gestore può diventare una funzione libera. Per gli altri metodi il tipo
// resta parte dell'identità, salvo lo stato del server condiviso.
func (inv *inventory) record(kind, file, symbol string, node ast.Node) {
	recv, name, method := strings.Cut(symbol, ".")
	if !method {
		name, recv = symbol, ""
	}
	if recv == "Server" || (recv == "State" && path.Dir(file) == apiRoot+"/shared") {
		recv = ""
	}
	first, n := utf8.DecodeRuneInString(name)
	key := kind + ":" + recv + "." + string(unicode.ToUpper(first)) + name[n:]
	if _, exists := inv.declarations[key]; exists {
		// Nessun trasferimento automatico se il nome è ambiguo in una delle due versioni.
		inv.declarations[key] = declaration{}
		return
	}
	inv.declarations[key] = declaration{file, symbol, mapCount(node)}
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
		src := old.declarations[key]
		dst := next.declarations[key]
		if path.Dir(src.file) != apiRoot || dst.file == "" || path.Dir(dst.file) == apiRoot {
			continue
		}
		pkg := path.Dir(dst.file)
		if path.Base(src.file) == path.Base(dst.file) {
			matched[src.file] = true
		}
		if n := min(src.maps, dst.maps); n > 0 {
			moves = append(moves, transfer{"maps", apiRoot, pkg, n})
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
