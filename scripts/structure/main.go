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
	"os/exec"
	"slices"
	"strings"
)

const listFile = "scripts/structure/limits.json"

func main() {
	check := flag.Bool("check", false, "verifica i massimi registrati")
	update := flag.Bool("update", false, "abbassa i massimi registrati")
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
	if base != "" {
		if err = checkBase(base, stored); err != nil {
			return err
		}
	}
	return verify(r.Limits, stored, update, listFile)
}

func verify(current, stored limits, update bool, path string) error {
	if err := current.within(stored); err != nil {
		return err
	}
	if stored.within(current) == nil {
		return nil
	}
	if !update {
		return fmt.Errorf("massimi da abbassare con go run ./scripts/structure -update")
	}
	var buf bytes.Buffer
	if err := encode(&buf, current); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}

// Anche chi modifica manualmente l'elenco deve rispettare i limiti già
// distribuiti. Solo il primo inserimento del file non ha un predecessore.
func checkBase(base string, stored limits) error {
	names, err := exec.Command("git", "ls-tree", "--name-only", base, "--", listFile).Output()
	if err != nil {
		return fmt.Errorf("base %q non leggibile: %w", base, err)
	}
	if len(names) == 0 {
		return nil
	}
	data, err := exec.Command("git", "show", base+":"+listFile).Output()
	if err != nil {
		return err
	}
	var previous limits
	if err = json.Unmarshal(data, &previous); err != nil {
		return err
	}
	if err = stored.within(previous); err != nil {
		return fmt.Errorf("rispetto a %s: %w", base, err)
	}
	return nil
}

func (l limits) within(allowed limits) error {
	var errors []string
	for group, entries := range l {
		for key, n := range entries {
			if max := allowed[group][key]; n > max {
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
	fmt.Printf("Mappe: %d. SQL: %d. Dipendenze fra aree: %d (%d coppie di pacchetti incluse le prove). nolint: %d. Simboli senza commento: %d.\n", l.count("maps"), l.count("sql"), len(l["areaDependencies"]), len(l["moduleImports"]), l.count("nolint"), l.count("undocumented"))
}
