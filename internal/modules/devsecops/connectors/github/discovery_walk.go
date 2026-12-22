package github

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Reference è il riferimento stabile al passaggio, nella forma repo/percorso@commit#Lriga.
func (e Evidence) Reference() string {
	return fmt.Sprintf("%s/%s@%s#L%d", e.Repo, e.Path, e.Commit, e.Line)
}

// Import hints only reorder files already returned by the pinned Git tree.
// Never resolve external packages, paths, URLs or commands from source code.
var importHint = regexp.MustCompile(`(?m)^\s*(?:(?:import|from|using|require|export|include|#include)\b[^\n]{0,180}?["'<]|(?:\w+\s+)?"|(?:from|import|using)\s+)([.a-zA-Z0-9_/-]{3,170})["'>; \t]?`)
var symbolHint = regexp.MustCompile(`\b[A-Z][a-zA-Z0-9]{4,60}\b`)

// importedPaths estrae dal testo i percorsi che i suggerimenti di import fanno supporre.
func importedPaths(file, text string) map[string]bool {
	paths := map[string]bool{}
	for _, match := range importHint.FindAllStringSubmatch(text, 40) {
		raw := match[1]
		if strings.HasPrefix(raw, ".") && strings.Contains(raw, "/") {
			raw = path.Join(path.Dir(file), raw)
		}
		if strings.HasPrefix(raw, "../") || strings.HasPrefix(raw, "/") {
			continue
		}
		paths[raw] = true
		if !strings.Contains(raw, "/") {
			paths[strings.ReplaceAll(raw, ".", "/")] = true
		}
	}
	return paths
}

// mentionedSymbols raccoglie, in minuscolo, i nomi che sembrano simboli citati nel testo.
func mentionedSymbols(text string) map[string]bool {
	symbols := map[string]bool{}
	for _, name := range symbolHint.FindAllString(text, 100) {
		symbols[strings.ToLower(name)] = true
	}
	return symbols
}

// linkScore dà il peso del legame tra un file dell'albero e i percorsi e i simboli citati (0 = nessun legame).
func linkScore(f string, paths, symbols map[string]bool) int {
	stem := strings.TrimSuffix(f, path.Ext(f))
	dir := path.Dir(f)
	switch {
	case paths[stem] || paths[f]:
		return 6
	case paths[dir] && dir != ".":
		return 4
	case symbols[strings.ToLower(path.Base(stem))]:
		return 3
	}
	for ref := range paths {
		if len(ref) >= 5 && (strings.HasSuffix(stem, "/"+ref) || strings.HasSuffix(ref, "/"+dir) && dir != "." && strings.Contains(dir, "/")) {
			return 2
		}
	}
	return 0
}

func nearbyPaths(file, text string, tree []string) []string {
	paths := importedPaths(file, text)
	symbols := mentionedSymbols(text)
	type link struct {
		file  string
		score int
	}
	var links []link
	for _, f := range tree {
		if f == file || !safeDiscoveryPath(f) || (path.Ext(f) == ".md" && path.Ext(file) != ".md") {
			continue
		}
		if score := linkScore(f, paths, symbols); score > 0 {
			links = append(links, link{f, score})
		}
	}
	sort.Slice(links, func(i, j int) bool {
		if links[i].score == links[j].score {
			return links[i].file < links[j].file
		}
		return links[i].score > links[j].score
	})
	var out []string
	for _, l := range links[:min(3, len(links))] {
		out = append(out, l.file)
	}
	return out
}

// Anchor a short excerpt on the strongest textual match rather than the
// beginning of a potentially long source file.
func passage(text string, terms []string, limit int) (string, int, int) {
	lines := strings.Split(text, "\n")
	best, at := 0, 0
	for i, line := range lines {
		low := strings.ToLower(line)
		score := 0
		for _, t := range terms {
			if len(t) >= 3 && strings.Contains(low, t) {
				score++
				if strings.Contains(low, t+"(") && (strings.Contains(low, "func ") || strings.Contains(low, "function ") || strings.Contains(low, "def ")) {
					score += 8
				}
			}
		}
		if score > best {
			best, at = score, i
		}
	}
	start := at
	before := 0
	for start > 0 && at-start < 5 && before+len(lines[start-1]) < 640 {
		start--
		before += len(lines[start])
	}
	return excerpt(strings.Join(lines[start:], "\n"), limit), start + 1, best
}

type candidatePath struct {
	file, via string
	depth     int
}

// walkQueue prepara i primi candidati: i percorsi che corrispondono ai termini e, se nessun file è
// nominato esplicitamente, i punti d'ingresso convenzionali.
func walkQueue(tree, terms, roots []string) (queue []candidatePath, exact bool) {
	// A named source file takes precedence over guesses from unrelated paths.
	exact = len(roots) > 0 && slices.Contains(terms, strings.ToLower(path.Base(roots[0])))
	for _, f := range roots {
		if exact && !slices.Contains(terms, strings.ToLower(path.Base(f))) {
			continue
		}
		queue = append(queue, candidatePath{file: f})
	}
	// Conventional entry points allow discovery of symbols whose file names
	// do not contain the words from the interview.
	entries := []string{"readme.md", "main.go", "main.py", "app.py", "src/index.ts", "src/app.tsx", "src/index.js", "app.js", "program.cs", "src/main.rs", "routes.rb", "index.php"}
	for _, f := range tree {
		if len(queue) >= 7 {
			break
		}
		if !exact && safeDiscoveryPath(f) && slices.Contains(entries, strings.ToLower(f)) && !slices.Contains(roots, f) {
			queue = append(queue, candidatePath{file: f})
		}
	}
	return queue, exact
}

// nextCandidates elenca i file vicini a x ancora da leggere; «via» dice da quale file si è arrivati, se x era rilevante.
func nextCandidates(x candidatePath, text string, tree []string, seen map[string]bool, relevant bool) []candidatePath {
	var next []candidatePath
	for _, f := range nearbyPaths(x.file, text, tree) {
		if seen[f] {
			continue
		}
		via := ""
		if relevant {
			via = x.file
		}
		next = append(next, candidatePath{file: f, via: via, depth: x.depth + 1})
	}
	return next
}

func walkEvidence(ctx context.Context, repo, sha string, tree, terms []string, partial bool, read func(string) ([]byte, error)) ([]Evidence, bool, error) {
	terms = sourceTerms(repo, terms)
	roots := rankPaths(tree, terms)
	queue, exact := walkQueue(tree, terms, roots)
	limit := excerptRunes
	if exact && len(queue) == 1 {
		limit *= 2
	}
	var extra Evidence
	best := 0
	seen := map[string]bool{}
	var out []Evidence
	for len(queue) > 0 && len(seen) < 8 && len(out) < 3 {
		if err := ctx.Err(); err != nil {
			return out, true, err
		}
		x := queue[0]
		queue = queue[1:]
		if seen[x.file] {
			continue
		}
		seen[x.file] = true
		b, err := read(x.file)
		if err != nil || !safeContent(b) {
			partial = true
			continue
		}
		text := string(b)
		snippet, line, hits := passage(text, terms, limit)
		relevant := hits > 0 || slices.Contains(roots, x.file) || x.via != ""
		if relevant {
			out = append(out, Evidence{Repo: repo, Path: x.file, Commit: sha, Text: snippet, Line: line, Via: x.via})
			if !exact {
				if other, score := companion(text, out[len(out)-1], terms); score > best {
					extra, best = other, score
				}
			}
		}
		if exact || x.depth >= 2 || len(out) == 3 {
			continue
		}
		// Prefer direct matches before inferred references.
		queue = append(queue, nextCandidates(x, text, tree, seen, relevant)...)
	}
	out, replaced := addCompanion(out, extra, best, terms)
	return out, partial || replaced || len(queue) > 0, nil
}
