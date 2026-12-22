package main

import (
	"fmt"
	"go/doc"
	"strings"
	"time"
)

// stats riassume la corsa: serve a vedere a colpo d'occhio quanto codice pubblico resta senza commento.
type stats struct {
	Packages, Generated, Symbols, Undocumented, NoPackageDoc int
}

func count(pkgs []*pkgInfo) stats {
	var st stats
	for _, p := range pkgs {
		st.Packages++
		if p.Generated {
			st.Generated++
			continue
		}
		if strings.TrimSpace(p.Doc.Doc) == "" {
			st.NoPackageDoc++
		}
		n, u := countSymbols(p.Doc)
		st.Symbols += n
		st.Undocumented += u
	}
	return st
}

// countSymbols conta i simboli esportati e quelli senza commento; un gruppo di costanti o variabili
// vale un commento solo se ce l'ha il gruppo o ognuna delle sue voci.
func countSymbols(d *doc.Package) (total, undocumented int) {
	add := func(n int, documented bool) {
		total += n
		if !documented {
			undocumented += n
		}
	}
	for _, v := range append(append([]*doc.Value{}, d.Consts...), d.Vars...) {
		add(len(v.Names), valueDocumented(v))
	}
	funcs := func(fs []*doc.Func) {
		for _, f := range fs {
			add(1, strings.TrimSpace(f.Doc) != "")
		}
	}
	funcs(d.Funcs)
	for _, t := range d.Types {
		add(1, strings.TrimSpace(t.Doc) != "")
		funcs(t.Funcs)
		funcs(t.Methods)
		for _, v := range append(append([]*doc.Value{}, t.Consts...), t.Vars...) {
			add(len(v.Names), valueDocumented(v))
		}
	}
	return total, undocumented
}

func valueDocumented(v *doc.Value) bool {
	if strings.TrimSpace(v.Doc) != "" {
		return true
	}
	for _, s := range v.Decl.Specs {
		if !specHasComment(s) {
			return false
		}
	}
	return len(v.Decl.Specs) > 0
}

func (s stats) summary(d time.Duration) string {
	return fmt.Sprintf("godocs: %d pacchetti (%d generati senza pagina), %d simboli esportati, %d senza commento, %d pacchetti senza commento di pacchetto, in %s",
		s.Packages, s.Generated, s.Symbols, s.Undocumented, s.NoPackageDoc, d.Round(time.Millisecond))
}
