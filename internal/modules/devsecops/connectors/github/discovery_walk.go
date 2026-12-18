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

func (e Evidence) Reference() string {
	return fmt.Sprintf("%s/%s@%s#L%d", e.Repo, e.Path, e.Commit, e.Line)
}

// Import hints only reorder files already returned by the pinned Git tree.
// Never resolve external packages, paths, URLs or commands from source code.
var importHint = regexp.MustCompile(`(?m)^\s*(?:(?:import|from|using|require|export|include|#include)\b[^\n]{0,180}?["'<]|(?:\w+\s+)?"|(?:from|import|using)\s+)([.a-zA-Z0-9_/-]{3,170})["'>; \t]?`)
var symbolHint = regexp.MustCompile(`\b[A-Z][a-zA-Z0-9]{4,60}\b`)

func nearbyPaths(file, text string, tree []string) []string {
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
	symbols := map[string]bool{}
	for _, name := range symbolHint.FindAllString(text, 100) {
		symbols[strings.ToLower(name)] = true
	}
	type link struct {
		file  string
		score int
	}
	var links []link
	for _, f := range tree {
		if f == file || !safeDiscoveryPath(f) {
			continue
		}
		stem := strings.TrimSuffix(f, path.Ext(f))
		dir := path.Dir(f)
		score := 0
		if paths[stem] || paths[f] {
			score = 6
		} else if paths[dir] && dir != "." {
			score = 4
		} else if symbols[strings.ToLower(path.Base(stem))] {
			score = 3
		} else {
			for ref := range paths {
				if len(ref) >= 5 && (strings.HasSuffix(stem, "/"+ref) || strings.HasSuffix(ref, "/"+dir) && dir != "." && strings.Contains(dir, "/")) {
					score = 2
					break
				}
			}
		}
		if score > 0 {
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
func passage(text string, terms []string) (string, int, int) {
	lines := strings.Split(text, "\n")
	best, at := 0, 0
	for i, line := range lines {
		low := strings.ToLower(line)
		score := 0
		for _, t := range terms {
			if len(t) >= 3 && strings.Contains(low, t) {
				score++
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
	str := []rune(strings.Join(lines[start:], "\n"))
	return string(str[:min(2200, len(str))]), start + 1, best
}

type candidatePath struct {
	file, via string
	depth     int
}

func walkEvidence(ctx context.Context, repo, sha string, tree, terms []string, partial bool, read func(string) ([]byte, error)) ([]Evidence, bool, error) {
	roots := rankPaths(tree, terms)
	var queue []candidatePath
	for _, f := range roots {
		queue = append(queue, candidatePath{file: f})
	}
	// Conventional entry points allow discovery of symbols whose file names
	// do not contain the words from the interview.
	entries := []string{"readme.md", "main.go", "main.py", "app.py", "src/index.ts", "src/app.tsx", "src/index.js", "app.js", "program.cs", "src/main.rs", "routes.rb", "index.php"}
	for _, f := range tree {
		if len(queue) >= 7 {
			break
		}
		if safeDiscoveryPath(f) && slices.Contains(entries, strings.ToLower(f)) && !slices.Contains(roots, f) {
			queue = append(queue, candidatePath{file: f})
		}
	}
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
		excerpt, line, hits := passage(text, terms)
		relevant := hits > 0 || slices.Contains(roots, x.file) || x.via != ""
		if relevant {
			out = append(out, Evidence{Repo: repo, Path: x.file, Commit: sha, Text: excerpt, Line: line, Via: x.via})
		}
		if x.depth >= 2 || len(out) == 3 {
			continue
		}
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
		// Try one direct dependency before the next independent starting point.
		if len(next) > 0 {
			queue = append(append(next[:1:1], queue...), next[1:]...)
		}
	}
	return out, partial || len(queue) > 0, nil
}
