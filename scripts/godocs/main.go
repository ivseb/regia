package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	root := flag.String("root", ".", "radice del repository")
	out := flag.String("out", filepath.Join("bin", "docs"), "cartella dove scrivere l'HTML")
	flag.Parse()
	start := time.Now()
	st, err := run(*root, *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "godocs:", err)
		os.Exit(1)
	}
	fmt.Println(st.summary(time.Since(start)))
}

// run legge i pacchetti sotto root e scrive indice e pagine in out.
func run(root, out string) (stats, error) {
	module, err := moduleName(root)
	if err != nil {
		return stats{}, err
	}
	pkgs, err := loadAll(root, module)
	if err != nil {
		return stats{}, err
	}
	if err := prepareOut(out); err != nil {
		return stats{}, err
	}
	st := count(pkgs)
	s := newSite(module, pkgs)
	if err := writeFile(filepath.Join(out, "index.html"), s.indexPage()); err != nil {
		return st, err
	}
	for _, p := range pkgs {
		if p.Generated {
			continue
		}
		if err := writeFile(filepath.Join(out, filepath.FromSlash(p.Dir), "index.html"), s.packagePage(p)); err != nil {
			return st, err
		}
	}
	return st, nil
}

// marker permette di riconoscere una cartella di uscita nostra prima di svuotarla.
const marker = "<!-- godocs -->"

// prepareOut toglie le pagine di una corsa precedente, ma solo se la cartella è stata scritta da
// questo comando: un -out sbagliato non deve cancellare altro.
func prepareOut(out string) error {
	data, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err == nil && containsMarker(data) {
		if err := os.RemoveAll(out); err != nil {
			return err
		}
	}
	return os.MkdirAll(out, 0o755)
}

func containsMarker(data []byte) bool {
	return len(data) > 0 && strings.Contains(string(data), marker)
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}
