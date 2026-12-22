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
	terms = sourceTerms(repo, terms)
	files, minimum := focusMatches(files, terms)
	limit := 3
	if deep {
		limit = 6
	}
	if !deep && (len(files) >= limit || (len(files) > 0 && len(src.hints) == 0)) {
		return files, partial, nil
	}
	if !deep && len(files) > 0 && slices.Contains(terms, strings.ToLower(path.Base(files[0].Path))) {
		return files, partial, nil
	}
	keys := sourceTerms(repo, expansionTerms(files, terms))
	hits, partial, err := collectExpansionHits(ctx, src, repo, files, terms, keys, minimum, deep, partial)
	if err != nil {
		return files, true, err
	}
	for _, hit := range hits {
		if len(files) >= limit {
			partial = true
			break
		}
		files = append(files, hit.e)
	}
	files, trimmed := trimEvidenceWindows(files, limit)
	return files, partial || trimmed, nil
}

// expansionHit è un estratto trovato nell'espansione, con il suo punteggio.
type expansionHit struct {
	e     Evidence
	score int
}

// collectExpansionHits legge i file candidati e raccoglie gli estratti pertinenti, dal migliore.
// partial diventa vero se un file non si legge o si raggiunge il limite dei file visitati.
func collectExpansionHits(ctx context.Context, src *discoverySource, repo string, files []Evidence, terms, keys []string, minimum int, deep, partial bool) ([]expansionHit, bool, error) {
	var hits []expansionHit
	for _, x := range expansionPaths(src, files, terms, deep) {
		if ctx.Err() != nil {
			return nil, true, ctx.Err()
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
		if score > 0 && (len(files) == 0 || x.via != "" || relatedPassage(text, terms, keys, minimum)) {
			hits = append(hits, expansionHit{Evidence{Repo: repo, Path: x.file, Commit: src.sha, Line: line, Text: text, Via: x.via}, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	return hits, partial, nil
}

// trimEvidenceWindows tiene al massimo «limit» finestre di testo: il raddoppio di una funzione usa due posti.
func trimEvidenceWindows(files []Evidence, limit int) ([]Evidence, bool) {
	used := 0
	for i, f := range files {
		used += len([]rune(f.Text))
		if used > limit*excerptRunes {
			return files[:i], true
		}
	}
	return files, false
}

// Una sigla condivisa da due domini non basta a giustificare un altro estratto.
// La soglia cresce con la pertinenza dell'estratto migliore. Un riferimento
// diretto o un simbolo trovato nei primi risultati rimangono sufficienti.
func relatedPassage(text string, terms, keys []string, minimum int) bool {
	if len(terms) <= 1 || coverage(text, terms) >= minimum {
		return true
	}
	low := strings.ToLower(text)
	for _, key := range keys {
		if !slices.Contains(terms, key) && strings.Contains(low, key) {
			return true
		}
	}
	return false
}

// Quando un file risponde già a gran parte della domanda, i risultati
// indipendenti devono coprire almeno metà dei suoi indizi. Conserviamo
// sempre i passaggi dello stesso file e le fonti richieste per nome.
func focusMatches(files []Evidence, terms []string) ([]Evidence, int) {
	best := 0
	anchor := ""
	for _, f := range files {
		if n := coverage(f.Text, terms); n > best {
			best = n
			anchor = f.Path
		}
	}
	minimum := max(2, (best+1)/2)
	if best < 5 {
		return files, minimum
	}
	return slices.DeleteFunc(slices.Clone(files), func(f Evidence) bool {
		return f.Path != anchor && f.Via == "" && !slices.Contains(terms, strings.ToLower(path.Base(f.Path))) && coverage(f.Text, terms) < minimum
	}), minimum
}
