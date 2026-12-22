// Il comando openapi genera la descrizione OpenAPI di un’area dell’API dal
// codice dei gestori, senza eseguirlo. Si lancia dalla radice del repository:
// go run ./scripts/openapi [-check] [-area demand].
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
	check := flag.Bool("check", false, "confronta il file senza scrivere")
	area := flag.String("area", "demand", "area di internal/api da descrivere")
	root := flag.String("root", ".", "radice del repository")
	flag.Parse()
	if err := run(*root, *area, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func destination(root, area string) string {
	return filepath.Join(root, "docs", "openapi", area+".json")
}

func run(root, area string, check bool) error {
	start := time.Now()
	data, rep, err := generate(root, area)
	if err != nil {
		return err
	}
	file := destination(root, area)
	if check {
		if err := compare(file, data); err != nil {
			return err
		}
	} else if err := writeFile(file, data); err != nil {
		return err
	}
	rep.print(time.Since(start))
	return nil
}

// generate legge i sorgenti dell’area e restituisce il documento serializzato.
func generate(root, area string) ([]byte, *report, error) {
	s, err := load(root, filepath.Join("internal", "api", area))
	if err != nil {
		return nil, nil, err
	}
	doc, rep, err := buildDocument(s, area)
	if err != nil {
		return nil, nil, err
	}
	return encode(doc), rep, nil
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

func (r *report) print(elapsed time.Duration) {
	fmt.Printf("Rotte trovate: %d. Operazioni generate: %d.\n", r.routes, r.operations)
	fmt.Printf("Con corpo della richiesta: %d (tipizzato: %d). Con risposta 2xx tipizzata: %d. Schemi in components: %d.\n", r.withBody, r.typedBody, r.typedSuccess, r.components)
	fmt.Printf("Campi senza schema preciso (any, RawMessage, MarshalJSON): %d.\n", len(r.looseFields))
	sort.Slice(r.todo, func(i, j int) bool {
		if r.todo[i].at != r.todo[j].at {
			return r.todo[i].at < r.todo[j].at
		}
		return r.todo[i].reason < r.todo[j].reason
	})
	if len(r.todo) > 0 {
		fmt.Printf("\nDa tipizzare (%d):\n", len(r.todo))
		for _, t := range r.todo {
			fmt.Printf("  %s:%s: %s\n", t.at, t.fn, t.reason)
		}
	}
	if len(r.looseFields) > 0 {
		fmt.Printf("\nCampi senza schema preciso:\n  %s\n", strings.Join(r.looseFields, "\n  "))
	}
	fmt.Printf("\nTempo: %s.\n", elapsed.Round(10*time.Millisecond))
}
