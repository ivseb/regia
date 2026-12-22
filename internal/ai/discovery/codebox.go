package discovery

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"regia/internal/platform/clip"
)

const (
	codeHits     = 35
	codeFileHits = 4
	codeLines    = 100
)

// codeFile dice da quale repository viene un percorso mostrato al modello.
type codeFile struct {
	repo int
	path string
	text string
}

// codeBox è il codice in memoria su cui lavorano gli strumenti. shown ricorda le righe mostrate: una prova può
// indicare solo quelle.
type codeBox struct {
	repos []Repo
	files map[string]codeFile
	paths []string
	shown map[string]map[int]bool
}

// newCodeBox prepara i percorsi; con più repository ognuno comincia con il nome del suo.
func newCodeBox(repos []Repo) *codeBox {
	b := &codeBox{repos: repos, files: map[string]codeFile{}, shown: map[string]map[int]bool{}}
	for i, r := range repos {
		prefix := ""
		if len(repos) > 1 {
			prefix = strings.TrimPrefix(r.Name, "https://github.com/") + "/"
		}
		for file, text := range r.Files {
			b.files[prefix+file] = codeFile{repo: i, path: file, text: text}
			b.paths = append(b.paths, prefix+file)
		}
	}
	slices.SortFunc(b.paths, func(x, y string) int {
		if d := codeRank(x) - codeRank(y); d != 0 {
			return d
		}
		return strings.Compare(x, y)
	})
	return b
}

// codeRank mette prima il codice delle regole, poi guide e note, poi i dati e per ultime le prove.
func codeRank(file string) int {
	low := "/" + strings.ToLower(file)
	for _, test := range []string{"_test.", ".test.", ".spec.", "/test/", "/tests/", "/e2e/", "/__tests__/"} {
		if strings.Contains(low, test) {
			return 4
		}
	}
	switch path.Ext(low) {
	case ".md", ".txt":
		return 1
	case ".sql":
		return 2
	case ".html":
		return 3
	}
	return 0
}

// overview presenta la struttura del codice: le cartelle dei primi due livelli e l'inizio delle note di chi lo scrive.
func (b *codeBox) overview() string {
	var out strings.Builder
	for i, r := range b.repos {
		counts := map[string]int{}
		for file := range r.Files {
			parts := strings.Split(file, "/")
			counts[strings.Join(parts[:min(2, len(parts)-1)], "/")]++
		}
		dirs := make([]string, 0, len(counts))
		for dir := range counts {
			dirs = append(dirs, dir)
		}
		slices.Sort(dirs)
		fmt.Fprintf(&out, "\nRepository %s, commit %s. Cartelle (numero di file):\n", r.Name, clip.Runes(r.Commit, 10))
		for _, dir := range dirs[:min(len(dirs), 80)] {
			fmt.Fprintf(&out, "%s/ (%d)\n", dir, counts[dir])
		}
		for _, name := range []string{"AGENTS.md", "README.md", "docs/architecture.md"} {
			if text := b.repos[i].Files[name]; text != "" {
				fmt.Fprintf(&out, "\nInizio di %s:\n%s\n", name, clip.Runes(text, 3500))
				break
			}
		}
	}
	return out.String()
}

// call esegue uno strumento e segnala a looking che cosa si sta leggendo.
func (b *codeBox) call(name string, input []byte, looking func(string)) string {
	var in struct {
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
		File    string `json:"file"`
		From    int    `json:"from"`
		To      int    `json:"to"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "Richiesta non leggibile: controlla i parametri."
	}
	note := in.Path
	if in.File != "" {
		note = in.File
	}
	if looking != nil && note != "" {
		looking(clip.Runes(note, 300))
	}
	switch name {
	case "search":
		return b.search(in.Pattern, strings.Trim(in.Path, "/"))
	case "list":
		return b.list(strings.Trim(in.Path, "/"))
	case "read":
		return b.read(in.File, in.From, in.To)
	}
	return "Strumento sconosciuto."
}

func inside(file, dir string) bool {
	return dir == "" || file == dir || strings.HasPrefix(file, dir+"/")
}

func (b *codeBox) search(pattern, dir string) string {
	if pattern == "" || len(pattern) > 300 {
		return "Indica che cosa cercare, in meno di 300 caratteri."
	}
	re, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		return "Espressione regolare non valida: " + err.Error()
	}
	var out strings.Builder
	total, more := 0, map[string]bool{}
	for _, file := range b.paths {
		text := b.files[file].text
		if !inside(file, dir) || !re.MatchString(text) {
			continue
		}
		found := 0
		for n, line := range strings.Split(text, "\n") {
			if !re.MatchString(line) {
				continue
			}
			if total++; total > codeHits {
				more[file] = true
			} else {
				b.show(file, n+1)
				fmt.Fprintf(&out, "%s:%d: %s\n", file, n+1, clip.Runes(strings.TrimSpace(line), 180))
			}
			if found++; found == codeFileHits {
				break
			}
		}
	}
	if total == 0 {
		return "Nessun risultato."
	}
	if total > codeHits {
		fmt.Fprintf(&out, "… altre %d righe in %d file: restringi la cartella o il testo", total-codeHits, len(more))
	}
	return out.String()
}

func (b *codeBox) list(dir string) string {
	seen := map[string]bool{}
	for _, file := range b.paths {
		if !inside(file, dir) || file == dir {
			continue
		}
		rest := file
		if dir != "" {
			rest = file[len(dir)+1:]
		}
		name, _, folder := strings.Cut(rest, "/")
		if folder {
			name += "/"
		}
		seen[name] = true
	}
	if len(seen) == 0 {
		return "Cartella vuota o inesistente."
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	slices.Sort(names)
	return strings.Join(names[:min(len(names), 150)], "\n")
}

func (b *codeBox) read(file string, from, to int) string {
	f, ok := b.files[file]
	if !ok {
		return "File non disponibile: usa un percorso restituito da search o list."
	}
	lines := strings.Split(f.text, "\n")
	from = min(max(from, 1), len(lines))
	if to < from {
		to = from + codeLines - 1
	}
	to = min(to, len(lines), from+codeLines-1)
	var out strings.Builder
	fmt.Fprintf(&out, "%s righe %d-%d di %d\n", file, from, to, len(lines))
	for n := from; n <= to; n++ {
		b.show(file, n)
		fmt.Fprintf(&out, "%d: %s\n", n, clip.Runes(lines[n-1], 260))
	}
	return out.String()
}

func (b *codeBox) show(file string, line int) {
	if b.shown[file] == nil {
		b.shown[file] = map[int]bool{}
	}
	b.shown[file][line] = true
}
