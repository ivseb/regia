package github

import (
	"crypto/sha256"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Indice locale dei simboli già osservati. La chiave comprende organizzazione,
// collegamento e blob. Un nuovo commit riusa solo i simboli dei blob identici.
// I testi e le domande non restano nella cache del servizio.
type sourceIndex struct {
	mu      sync.Mutex
	symbols map[[32]byte]symbolEntry
	plans   map[[32]byte]searchPlan
}
type symbolEntry struct {
	vector map[string]float64
	until  time.Time
}
type searchPlan struct {
	paths []string
	until time.Time
}

var symbolWord = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9_]{2,63}`)
var wordBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// Vettori sparsi di identificatori e parole dei nomi composti. Il confronto
// per coseno non richiede chiamate a un modello e non salva il codice.
func symbolVector(lines []string) map[string]float64 {
	v := map[string]float64{}
	for _, line := range lines {
		if len(v) >= 256 {
			break
		}
		for _, word := range symbolWord.FindAllString(line, 12) {
			lower := strings.ToLower(word)
			v[lower]++
			split := strings.ToLower(wordBoundary.ReplaceAllString(word, "$1 $2"))
			if split != lower || strings.Contains(split, "_") {
				for _, part := range strings.Fields(strings.ReplaceAll(split, "_", " ")) {
					if len(part) >= 3 {
						v[part]++
					}
				}
			}
		}
	}
	var norm float64
	for _, n := range v {
		norm += n * n
	}
	for k := range v {
		v[k] /= math.Sqrt(norm)
	}
	return v
}

func (ix *sourceIndex) remember(key [32]byte, content []byte) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	now := time.Now()
	if now.Before(ix.symbols[key].until) {
		return
	}
	if len(ix.symbols) >= 512 {
		ix.symbols = nil
	}
	if ix.symbols == nil {
		ix.symbols = make(map[[32]byte]symbolEntry)
	}
	var lines []string
	for _, line := range strings.Split(string(content), "\n") {
		if len(lines) >= 100 {
			break
		}
		if blockStart.MatchString(strings.TrimSpace(line)) || strings.Contains(line, "import ") {
			lines = append(lines, line[:min(200, len(line))])
		}
	}
	ix.symbols[key] = symbolEntry{symbolVector(lines), now.Add(time.Hour)}
}

func blobKey(scope, file, blob string) [32]byte {
	return sha256.Sum256([]byte(scope + "\x00" + file + "\x00" + blob))
}

// La stessa domanda, fino alla conferma dell'anteprima, mantiene lo stesso
// ordine anche se nel frattempo un'altra ricerca arricchisce l'indice.
func (ix *sourceIndex) rank(src *discoverySource, scope string, terms []string) []string {
	plan := blobKey(scope, strings.Join(terms, "\x00"), src.sha)
	ix.mu.Lock()
	defer ix.mu.Unlock()
	now := time.Now()
	if cached := ix.plans[plan]; now.Before(cached.until) {
		return slices.Clone(cached.paths)
	}
	query := symbolVector(terms)
	type match struct {
		path   string
		weight float64
	}
	var hits []match
	for _, file := range src.paths {
		if src.blobs[file] == "" || len(ix.symbols) == 0 {
			continue
		}
		entry, ok := ix.symbols[blobKey(scope, file, src.blobs[file])]
		if !ok || !now.Before(entry.until) {
			continue
		}
		var score float64
		for word, n := range query {
			score += n * entry.vector[word]
		}
		if score > 0.065 {
			hits = append(hits, match{file, math.Round(score * 10000)})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].weight == hits[j].weight {
			return hits[i].path < hits[j].path
		}
		return hits[i].weight > hits[j].weight
	})
	var paths []string
	for _, h := range hits[:min(len(hits), 4)] {
		paths = append(paths, h.path)
	}
	if len(ix.plans) >= 512 {
		ix.plans = nil
	}
	if ix.plans == nil {
		ix.plans = map[[32]byte]searchPlan{}
	}
	ix.plans[plan] = searchPlan{slices.Clone(paths), now.Add(10 * time.Minute)}
	return paths
}

func (s *Service) prepareIndex(src *discoverySource, tenant string, target SourceTarget, terms []string) {
	scope := strings.Join([]string{tenant, target.Repository, target.Name, target.Revision}, "\x00")
	src.paths = sourcePaths(src.paths, terms)
	src.hints = s.index.rank(src, scope, sourceTerms(target.Name, terms))
	src.visited = map[string][]byte{}
	read := src.read
	src.read = func(file string) ([]byte, error) {
		if b, found := src.visited[file]; found {
			return b, nil
		}
		if len(src.visited) >= 12 || !safeDiscoveryPath(file) {
			return nil, ErrRepoNotFound
		}
		src.visited[file] = nil
		b, err := read(file)
		if err != nil || !safeContent(b) {
			return nil, err
		}
		src.visited[file] = b
		if hash := src.blobs[file]; hash != "" {
			s.index.remember(blobKey(scope, file, hash), b)
		}
		return b, nil
	}
}
