// Il comando openapi genera la descrizione OpenAPI dell’API dal codice dei
// gestori, senza eseguirlo: un file per area di internal/api. Si lancia dalla
// radice del repository: go run ./scripts/openapi [-check] [-area demand].
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func main() {
	check := flag.Bool("check", false, "confronta i file senza scrivere")
	area := flag.String("area", "", "area di internal/api da descrivere (vuoto: tutte)")
	root := flag.String("root", ".", "radice del repository")
	flag.Parse()
	if err := run(*root, *area, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

const apiDir = "internal/api"

func destination(root, area string) string {
	return filepath.Join(root, "docs", "openapi", area+".json")
}

// run descrive un'area, con l'elenco completo di ciò che resta da tipizzare, oppure tutte, con
// una riga per area.
func run(root, area string, check bool) error {
	start := time.Now()
	if area == "" {
		return runAll(root, check, start)
	}
	data, rep, err := generate(root, area)
	if err != nil {
		return err
	}
	if data == nil {
		return fmt.Errorf("%s/%s non registra rotte", apiDir, area)
	}
	if err := store(destination(root, area), data, check); err != nil {
		return err
	}
	rep.print(time.Since(start))
	return nil
}

func store(file string, data []byte, check bool) error {
	if check {
		return compare(file, data)
	}
	return writeFile(file, data)
}

// runAll descrive ogni area che registra rotte. Non si ferma alla prima area che non passa: le
// elenca tutte, così chi corregge vede il lavoro intero.
func runAll(root string, check bool, start time.Time) error {
	areas, err := listAreas(root)
	if err != nil {
		return err
	}
	var failed []string
	total := &report{}
	described := map[string]bool{}
	for _, area := range areas {
		data, rep, err := generate(root, area)
		if rep != nil && rep.routes > 0 {
			total.add(rep)
			fmt.Println(rep.line(area))
		}
		if err == nil && data != nil {
			described[area] = true
			err = store(destination(root, area), data, check)
		}
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", area, err))
		}
	}
	// Una generazione incompleta non deve eliminare il file dell’area in errore.
	if len(failed) == 0 {
		if err := orphans(root, described, check); err != nil {
			failed = append(failed, err.Error())
		}
	}
	fmt.Printf("%s\nAree descritte: %d. Tempo: %s.\n", total.line("totale"), len(described), time.Since(start).Round(10*time.Millisecond))
	if len(failed) > 0 {
		return fmt.Errorf("%s", strings.Join(failed, "\n"))
	}
	return nil
}

// listAreas elenca le cartelle di internal/api: ognuna è un pacchetto con le sue rotte.
func listAreas(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, apiDir))
	if err != nil {
		return nil, err
	}
	out := []string{"core"}
	for _, e := range entries {
		if e.IsDir() && e.Name() != "testdata" {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// orphans tratta le descrizioni rimaste da un'area che non c'è più o non registra più rotte:
// le toglie quando si rigenera, le segnala quando si controlla.
func orphans(root string, described map[string]bool, check bool) error {
	files, err := filepath.Glob(destination(root, "*"))
	if err != nil {
		return err
	}
	var stale []string
	for _, f := range files {
		if described[strings.TrimSuffix(filepath.Base(f), ".json")] {
			continue
		}
		if check {
			stale = append(stale, f)
		} else if err := os.Remove(f); err != nil {
			return err
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("descrizioni senza area, lancia make openapi: %s", strings.Join(stale, ", "))
	}
	return nil
}

// generate legge i sorgenti dell’area e restituisce il documento serializzato, o niente se
// l'area non registra rotte.
func generate(root, area string) ([]byte, *report, error) {
	dir := filepath.Join(apiDir, area)
	if area == "core" {
		dir = apiDir
	}
	s, err := load(root, dir)
	if err != nil {
		return nil, nil, err
	}
	doc, rep, err := buildDocument(s, area)
	if err != nil {
		return nil, nil, err
	}
	if err := rep.validate(); err != nil {
		return nil, rep, err
	}
	if doc == nil {
		return nil, rep, nil
	}
	return encode(doc), rep, nil
}

func (r *report) validate() error {
	if len(r.todo) == 0 {
		return nil
	}
	var details []string
	for _, item := range r.todo {
		details = append(details, fmt.Sprintf("%s %s: %s", item.at, item.fn, item.reason))
	}
	sort.Strings(details)
	return fmt.Errorf("%d contratti irrisolti\n%s", len(details), strings.Join(details, "\n"))
}

// encode serializza con le chiavi in ordine, così il file non cambia da una corsa all’altra.
func encode(doc map[string]any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func writeFile(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

func compare(file string, want []byte) error {
	have, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("%s non si legge (%w): lancia make openapi", file, err)
	}
	if bytes.Equal(have, want) {
		return nil
	}
	return fmt.Errorf("%s non è aggiornato, lancia make openapi:\n%s", file, lineDiff(string(have), string(want)))
}

// lineDiff elenca le righe presenti solo nel file su disco (-) o solo in quello generato (+).
func lineDiff(have, want string) string {
	count := func(s string) map[string]int {
		m := map[string]int{}
		for _, l := range strings.Split(s, "\n") {
			m[l]++
		}
		return m
	}
	h, w := count(have), count(want)
	var out []string
	for _, l := range strings.Split(have, "\n") {
		if h[l] > w[l] {
			h[l]--
			out = append(out, "- "+l)
		}
	}
	for _, l := range strings.Split(want, "\n") {
		if w[l] > h[l] {
			w[l]--
			out = append(out, "+ "+l)
		}
	}
	const limit = 40
	if len(out) > limit {
		out = append(out[:limit], fmt.Sprintf("… e altre %d righe", len(out)-limit))
	}
	return strings.Join(out, "\n")
}

// line riassume un'area in una riga.
func (r *report) line(name string) string {
	return fmt.Sprintf("%-16s rotte %4d, senza metodo %d, operazioni %4d, corpo tipizzato %3d/%-3d, risposta 2xx tipizzata %4d, da tipizzare %3d",
		name, r.routes, len(r.catchAll), r.operations, r.typedBody, r.withBody, r.typedSuccess, len(r.todo))
}

func (r *report) add(o *report) {
	r.routes += o.routes
	r.catchAll = append(r.catchAll, o.catchAll...)
	r.operations += o.operations
	r.withBody += o.withBody
	r.typedBody += o.typedBody
	r.typedSuccess += o.typedSuccess
	r.todo = append(r.todo, o.todo...)
}

func (r *report) print(elapsed time.Duration) {
	fmt.Printf("Rotte trovate: %d. Operazioni generate: %d.\n", r.routes, r.operations)
	fmt.Printf("Con corpo della richiesta: %d (tipizzato: %d). Con risposta 2xx tipizzata: %d. Schemi in components: %d.\n", r.withBody, r.typedBody, r.typedSuccess, r.components)
	fmt.Printf("Campi senza schema preciso (any, RawMessage, MarshalJSON): %d.\n", len(r.looseFields))
	if len(r.looseFields) > 0 {
		fmt.Printf("\nCampi senza schema preciso:\n  %s\n", strings.Join(r.looseFields, "\n  "))
	}
	fmt.Printf("\nTempo: %s.\n", elapsed.Round(10*time.Millisecond))
}
