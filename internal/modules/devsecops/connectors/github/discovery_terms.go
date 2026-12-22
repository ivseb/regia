package github

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Technical identifiers would otherwise be split into generic words by the
// natural language tokenizer. They are ranking hints, never paths to fetch.
var codeIdentifier = regexp.MustCompile(`\b[A-Za-z0-9_][A-Za-z0-9_-]{1,95}\.[a-zA-Z]{1,8}\b|\b[A-Za-z]+[a-z][A-Z][A-Za-z0-9_]{2,72}\b`)

// DiscoveryCodeTerms ricava dai testi al più 20 termini tecnici in minuscolo (nomi di file, identificatori, parole di dominio). Servono solo a ordinare i file già presenti nell'albero del repository: non sono mai percorsi da scaricare.
func DiscoveryCodeTerms(materials, topics []string) []string {
	var terms []string
	add := func(term string) {
		if len(terms) < 20 && !slices.Contains(terms, term) {
			terms = append(terms, term)
		}
	}
	for _, part := range materials {
		for _, id := range codeIdentifier.FindAllString(part, 8) {
			if strings.Contains(id, ".") && !safeDiscoveryPath(id) && !safeDiscoveryPath(workflowDir+id) {
				continue
			}
			add(strings.ToLower(id))
		}
		if len(terms) >= 8 {
			break
		}
	}
	// Una funzione può essere nominata nella domanda senza il file che la
	// contiene. I nomi composti restano prioritari rispetto ai singoli termini.
	if len(materials) > 0 {
		for _, id := range codeIdentifier.FindAllString(materials[0], 8) {
			if strings.Contains(id, ".") {
				continue
			}
			for _, word := range strings.Fields(wordBoundary.ReplaceAllString(id, "$1 $2")) {
				if len(word) >= 5 && len(terms) < 12 {
					add(strings.ToLower(word))
				}
			}
		}
	}
	// Keep domain terms even when a long interview ranks them below the
	// first twelve keywords. These hints never affect business search.
	if len(materials) > 0 {
		scope := strings.ToLower(materials[0])
		for _, pair := range [][2]string{
			{"vulnerabil", "vuln"}, {"rilasci", "release"}, {"approvazion", "approval"},
			{"permess", "permission"}, {"pianificazion", "planning"}, {"accesso", "access"},
			{"policy", "policy"}, {"regole", "policy"}, {"predefinit", "default"},
			{"scadenz", "due"}, {"espost", "exposed"},
		} {
			if strings.Contains(scope, pair[0]) {
				add(pair[1])
			}
		}
	}
	for _, topic := range topics {
		add(topic)
	}
	return terms
}

func pathScore(file string, terms []string) int {
	low := strings.ToLower(file)
	base := path.Base(low)
	stem := strings.TrimSuffix(base, path.Ext(base))
	score := 0
	// Il nome di una funzione può contenere quello del file, ad esempio
	// DefaultShippingPolicy in shipping_policy.go.
	compact := strings.ReplaceAll(strings.ReplaceAll(stem, "_", ""), "-", "")
	for _, term := range terms {
		if len(compact) >= 7 && len(term) > len(compact) && strings.HasSuffix(term, compact) {
			score += 8
		}
		if len(term) < 3 || !strings.Contains(low, term) {
			continue
		}
		score++
		if strings.Contains(base, term) {
			score += 3
		}
		if term == base {
			score += 100
		}
		if term == stem {
			score += 2
		}
	}
	if score <= 0 {
		return 0
	}
	if strings.HasSuffix(stem, "_test") || strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") || strings.Contains(low, "/i18n/") || strings.HasPrefix(low, "docs/") || strings.HasPrefix(low, "migrations/") {
		score = max(1, score-4)
	}
	return score
}

// Il nome del prodotto ricorre anche nei file estranei alla domanda.
// Applichiamo lo stesso criterio alla ricerca iniziale, all'indice e agli approfondimenti.
func sourceTerms(repo string, terms []string) []string {
	if len(terms) < 2 {
		return terms
	}
	name := path.Base(repo)
	out := make([]string, 0, len(terms))
	for _, t := range terms {
		if !strings.EqualFold(name, t) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

var examplePath = regexp.MustCompile(`(^|/)(devtools|bench|mocks?|__mocks__|fakes?|demos?|examples?|samples?|tests?|__tests__|e2e|itest)/|(^|/)(demo|mock|fake|test)[_-]|(_test|[.]test|[.]spec|_mock|_fake)[.][a-z]+$`)

// Le simulazioni non descrivono il comportamento dell'applicazione in esercizio.
// Restano consultabili per nome esplicito o con la ricerca manuale.
// L'albero del commit è condiviso fra le ricerche e deve restare intatto.
func sourcePaths(paths, terms []string) []string {
	return slices.DeleteFunc(slices.Clone(paths), func(file string) bool {
		low := strings.ToLower(file)
		return examplePath.MatchString(low) && !slices.Contains(terms, path.Base(low))
	})
}
