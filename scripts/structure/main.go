// Il comando structure misura i sorgenti Go senza compilare Regia.
// Si esegue dalla radice del repository con go run ./scripts/structure.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

const listFile = "scripts/structure/limits.json"

func main() {
	check := flag.Bool("check", false, "verifica i massimi registrati")
	update := flag.Bool("update", false, "aggiorna i massimi per riduzioni e spostamenti")
	base := flag.String("base", "", "riferimento Git di cui rispettare i massimi")
	asJSON := flag.Bool("json", false, "mostra tutte le misure in JSON")
	flag.Parse()
	if err := run(*check, *update, *base, *asJSON); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(check, update bool, base string, asJSON bool) error {
	r, err := measure(".")
	if err != nil {
		return err
	}
	if asJSON {
		if err := encode(os.Stdout, r); err != nil {
			return err
		}
	} else {
		r.print(!check && !update)
	}
	if !check && !update {
		return nil
	}
	data, err := os.ReadFile(listFile)
	if err != nil {
		return err
	}
	var stored limits
	if err = json.Unmarshal(data, &stored); err != nil {
		return err
	}
	moves, inherit, err := checkBase(base, stored, r)
	if err != nil {
		return err
	}
	return verifyWithin(r.Limits, stored, inherit(stored, r.Limits), update, listFile, moves...)
}

func verify(current, stored limits, update bool, path string, moves ...transfer) error {
	return verifyWithin(current, stored, stored, update, path, moves...)
}

// budget è il registro salvato dopo aver seguito i moduli divisi in
// sottopacchetti: coincide con stored quando non ce ne sono.
func verifyWithin(current, stored, budget limits, update bool, path string, moves ...transfer) error {
	if current.within(stored) == nil && stored.within(current) == nil {
		return nil
	}
	if err := current.within(budget.adjusted(current, moves)); err != nil {
		return err
	}
	if !update {
		return fmt.Errorf("massimi da aggiornare con go run ./scripts/structure -update")
	}
	var buf bytes.Buffer
	if err := encode(&buf, current); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}

func (l limits) within(allowed limits) error {
	var errors []string
	for group, entries := range l {
		for key, n := range entries {
			if n < 0 {
				errors = append(errors, fmt.Sprintf("%s %s: %d < 0", group, key, n))
			} else if max := allowed[group][key]; n > max {
				errors = append(errors, fmt.Sprintf("%s %s: %d > %d", group, key, n, max))
			}
		}
	}
	if len(errors) == 0 {
		return nil
	}
	slices.Sort(errors)
	return fmt.Errorf("limiti di struttura superati:\n%s", strings.Join(errors, "\n"))
}

func encode(w io.Writer, value any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(value)
}

func (l limits) count(group string) int {
	total := 0
	for _, n := range l[group] {
		total += n
	}
	return total
}

func (r *report) print(details bool) {
	var files, lines int
	if details {
		fmt.Println("pacchetto\tfile\trighe\tmappe\tSQL")
	}
	l := r.Limits
	for _, pkg := range slices.Sorted(maps.Keys(r.Packages)) {
		s := r.Packages[pkg]
		files += s.Files
		lines += s.Lines
		if details {
			fmt.Printf("%s\t%d\t%d\t%d\t%d\n", pkg, s.Files, s.Lines, l["maps"][pkg], l["sql"][pkg])
		}
	}
	fmt.Printf("Struttura Go: %d pacchetti, %d file, %d righe, %d file oltre 600.\n", len(r.Packages), files, lines, len(l["longFiles"]))
	fmt.Printf("Funzioni: %d. Oltre 80/200 righe: %d/%d fisiche, %d/%d con funlen.\n", r.Functions, r.PhysicalOver80, r.PhysicalOver200, len(l["longFunctions"]), r.Over200)
	fmt.Printf("Mappe: %d. SQL: %d. Chiamate generate: %d. Dipendenze fra aree: %d (%d coppie di pacchetti incluse le prove). nolint: %d. Simboli senza commento: %d.\n", l.count("maps"), l.count("sql"), r.GeneratedQueries, len(l["areaDependencies"]), len(l["moduleImports"]), l.count("nolint"), l.count("undocumented"))
}
