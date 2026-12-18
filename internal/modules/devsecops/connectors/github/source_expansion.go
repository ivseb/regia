package github

import (
	"context"
	"path"
	"slices"
	"sort"
	"strings"
)

// I risultati aggiuntivi devono portare evidenza oltre al nome del file.
// Prima i simboli noti, poi gli import e i file affini dello stesso modulo.
func expansionPaths(src *discoverySource, files []Evidence, terms []string, deep bool) []candidatePath {
	var queue []candidatePath
	for _, f := range src.hints {
		queue = append(queue, candidatePath{file: f})
	}
	if !deep {
		return queue
	}
	for _, f := range files {
		for _, link := range nearbyPaths(f.Path, string(src.visited[f.Path]), src.paths) {
			queue = append(queue, candidatePath{file: link, via: f.Path})
		}
	}
	for _, f := range files {
		dir := path.Dir(f.Path)
		stem, _, _ := strings.Cut(strings.ToLower(path.Base(f.Path)), ".")
		prefix, _, _ := strings.Cut(stem, "_")
		for _, p := range src.paths {
			if len(queue) > 64 {
				break
			}
			if path.Dir(p) == dir && len(prefix) > 2 && strings.HasPrefix(strings.ToLower(path.Base(p)), prefix) && safeDiscoveryPath(p) {
				queue = append(queue, candidatePath{file: p, via: f.Path})
			}
		}
	}
	for _, p := range rankPaths(src.paths, terms) {
		queue = append(queue, candidatePath{file: p})
	}
	return queue
}

func expansionTerms(files []Evidence, terms []string) []string {
	keys := slices.Clone(terms)
	for _, f := range files {
		for _, id := range codeIdentifier.FindAllString(f.Text, 12) {
			if len(keys) < 32 && !strings.Contains(id, ".") && !slices.Contains(keys, strings.ToLower(id)) {
				keys = append(keys, strings.ToLower(id))
			}
		}
	}
	return keys
}

func expandEvidence(ctx context.Context, src *discoverySource, repo string, files []Evidence, terms []string, partial, deep bool) ([]Evidence, bool, error) {
	limit := 3
	if deep {
		limit = 6
	}
	if !deep && len(files) >= limit {
		return files, partial, nil
	}
	if !deep && len(files) > 0 && slices.Contains(terms, strings.ToLower(path.Base(files[0].Path))) {
		return files, partial, nil
	}
	keys := expansionTerms(files, terms)
	type match struct {
		e     Evidence
		score int
	}
	var hits []match
	for _, x := range expansionPaths(src, files, terms, deep) {
		if ctx.Err() != nil {
			return files, true, ctx.Err()
		}
		if len(src.visited) >= 12 {
			partial = true
			break
		}
		if _, ok := src.visited[x.file]; ok {
			continue
		}
		b, err := src.read(x.file)
		if err != nil || len(b) == 0 {
			partial = true
			continue
		}
		text, line, score := passage(string(b), keys, excerptRunes)
		if score > 0 {
			hits = append(hits, match{Evidence{Repo: repo, Path: x.file, Commit: src.sha, Line: line, Text: text, Via: x.via}, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	for _, hit := range hits {
		if len(files) >= limit {
			partial = true
			break
		}
		files = append(files, hit.e)
	}
	// Al massimo sei finestre: il raddoppio di una funzione usa due posti.
	used := 0
	for i, f := range files {
		used += len([]rune(f.Text))
		if used > limit*excerptRunes {
			return files[:i], true, nil
		}
	}
	return files, partial, nil
}
