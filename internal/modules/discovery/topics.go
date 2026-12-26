package discovery

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
)

var words = regexp.MustCompile(`[\pL\pN]+`)
var ignored = map[string]bool{}

func init() {
	// Request wording alone is not evidence that an application, a past
	// project or a document is related to the current initiative.
	for _, word := range strings.Fields("analisi applicazione applicazioni assistant autorizzato aziendale chiarire codice code confronta contesto conoscere numeri parametri senza dicono stesso prima dopo fonti indica leggere quali riferimento riferimenti chiarimento prossime incontro intervista copertura dillo direttamente domanda domande estratti evidenza file funziona gruppo informazioni ipotizzare limiti massimo modello numerici obiettivi progetto processo quanti quante quale quali quanto repository ricerca risposta riscontri tecnico tecnica tecniche tecnici trova trovato verificare verifica sources source search answer technical project application context please about check function implementation") {
		ignored[word] = true
	}
	for _, word := range strings.Fields("abbiamo about alcuni alla alle altre altro anche avere azienda before che chi come con cosa could dal dalla data degli dell della delle deve devono essere fare from già gruppo hanno have improve interview intervista into lavoro loro migliorare more must need nel nella nelle non nostro nuova nuovo obiettivo ogni per più possiamo possibile prima progetto project proposta quale quanto quello questa queste questo regole rendere richiesta richieste rispetto should solo sono stato sulla sulle team that their these this trascrizione tutti tutto una user utente utenti verbale viene vogliamo voglio vorrei want what when which will with would") {
		ignored[word] = true
	}
}

// Topics ranks terms locally. Short application codes survive the natural language
// filter. Repetition in a single interview matters less than independent sources.
func Topics(sources ...string) []string {
	score := map[string]int{}
	for _, source := range sources {
		seen := map[string]int{}
		for _, token := range words.FindAllString(source, -1) {
			word := strings.ToLower(token)
			n := len([]rune(word))
			if n < 3 || n > 36 || ignored[word] || strings.IndexFunc(word, unicode.IsLetter) < 0 {
				continue
			}
			acronym := token == strings.ToUpper(token) && n <= 12
			if !acronym && n < 5 {
				continue
			}
			if seen[word] == 0 {
				score[word] += 4
				if acronym {
					score[word] += 6
				}
			}
			if seen[word] < 3 {
				score[word]++
			}
			seen[word]++
		}
	}
	out := make([]string, 0, len(score))
	for word := range score {
		out = append(out, word)
	}
	sort.Slice(out, func(i, j int) bool {
		if score[out[i]] == score[out[j]] {
			return out[i] < out[j]
		}
		return score[out[i]] > score[out[j]]
	})
	return out[:min(12, len(out))]
}

// Passages tiene le righe che parlano della domanda con quella prima e quella dopo, fino a most caratteri.
func Passages(body string, terms []string, most int) string {
	lines := strings.Split(body, "\n")
	keep := make([]bool, len(lines))
	for i, line := range lines {
		low := strings.ToLower(line)
		if slices.ContainsFunc(terms, func(t string) bool { return strings.Contains(low, t) }) {
			for j := max(0, i-1); j <= min(len(lines)-1, i+1); j++ {
				keep[j] = true
			}
		}
	}
	var out []string
	size := 0
	for i, line := range lines {
		if !keep[i] {
			continue
		}
		if size += len([]rune(line)); size > most {
			break
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
