package main

import (
	"maps"
	"path"
	"slices"
	"strings"
)

// Le radici che si dividono in sottopacchetti: i moduli di dominio e il nucleo.
const (
	modulesRoot = "internal/modules"
	engineRoot  = "internal/engine"
)

// splitCandidate dice se un pacchetto sta sotto una radice che si divide.
func splitCandidate(pkg string) bool {
	return strings.HasPrefix(pkg, modulesRoot+"/") || strings.HasPrefix(pkg, engineRoot+"/")
}

// Una famiglia associa ogni pacchetto nato dalla divisione di un modulo al
// pacchetto da cui è uscito: il più vicino che lo contiene e che c'era già.
// I massimi del pacchetto d'origine valgono per tutta la famiglia, così uno
// spostamento non passa per codice nuovo e il totale non può crescere.
type family map[string]string

func splitFamily(old, current *report) family {
	f := family{}
	for pkg := range current.Packages {
		if _, known := old.Packages[pkg]; known || !splitCandidate(pkg) {
			continue
		}
		for dir := path.Dir(pkg); dir != "internal" && dir != "."; dir = path.Dir(dir) {
			if _, known := old.Packages[dir]; known {
				f[pkg] = dir
				break
			}
		}
	}
	return f
}

// La voce d'origine ha la stessa forma di quella nuova, nel pacchetto da cui
// la dichiarazione o il file sono usciti.
func (f family) origin(group, key string) string {
	switch group {
	case "sql", "maps":
		return f[key]
	case "undocumented":
		for pkg, from := range f {
			if rest, ok := strings.CutPrefix(key, pkg+"."); ok {
				return from + "." + rest
			}
		}
	case "longFiles", "nolint", "reverseImports", "longFunctions":
		file, rest := key, ""
		if i := strings.Index(key, ".go"); i >= 0 {
			file, rest = key[:i+3], key[i+3:]
		}
		if from, ok := f[path.Dir(file)]; ok {
			return from + "/" + path.Base(file) + rest
		}
	}
	return ""
}

// Una funzione può cambiare file e acquisire la maiuscola quando passa in un
// altro pacchetto: la si riconosce dal ricevente e dal nome.
func functionIdentity(key string) string {
	file, symbol, _ := strings.Cut(key, ".go:")
	recv, name, method := strings.Cut(symbol, ".")
	if !method {
		recv, name = "", symbol
	}
	if name != "" {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	return path.Dir(file) + ":" + recv + "." + name
}

// inherited sposta nei pacchetti nuovi la parte di massimo che il pacchetto
// d'origine ha liberato. Non crea capienza: ogni unità data a una voce nuova
// è tolta alla voce da cui proviene.
func (l limits) inherited(f family, target limits, oldUses, uses map[string]bool) limits {
	if len(f) == 0 {
		return l
	}
	out := limits{}
	for group, entries := range l {
		out[group] = maps.Clone(entries)
	}
	functions := map[string][]string{}
	for key := range out["longFunctions"] {
		id := functionIdentity(key)
		functions[id] = append(functions[id], key)
	}
	for _, group := range []string{"sql", "maps", "undocumented", "longFiles", "nolint", "reverseImports", "longFunctions"} {
		for _, key := range slices.Sorted(maps.Keys(target[group])) {
			from := f.origin(group, key)
			if from == "" {
				continue
			}
			sources := []string{from}
			if group == "longFunctions" {
				sources = functions[functionIdentity(from)]
			}
			for _, src := range sources {
				n := min(target[group][key]-out[group][key], out[group][src]-target[group][src])
				if n > 0 {
					if out[group] == nil {
						out[group] = map[string]int{}
					}
					out[group][src] -= n
					out[group][key] += n
				}
			}
		}
	}
	// Di un'altra area un pacchetto nuovo può usare solo ciò che il pacchetto
	// d'origine usava già.
	for use := range uses {
		edge, symbol, _ := strings.Cut(use, " -> ")
		dest, name, _ := strings.Cut(symbol, " ")
		if from, ok := f[edge]; ok && oldUses[from+" -> "+dest+" "+name] {
			if out["moduleImports"] == nil {
				out["moduleImports"] = map[string]int{}
			}
			out["moduleImports"][edge+" -> "+dest]++
		}
	}
	return out
}
