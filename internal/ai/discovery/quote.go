package discovery

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	lineRunes = 500
	partRunes = 45000
)

var (
	momentMark  = regexp.MustCompile(`^\W{0,2}((?:\d{1,2}:)?\d{1,2}:\d{2})\b`)
	sentenceEnd = regexp.MustCompile(`[.!?…]["»”)]?\s+`)
)

// splitLines divide un testo in righe da numerare. Un capoverso lungo si divide alle frasi, così una riga
// indica un punto preciso.
func splitLines(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		for len([]rune(line)) > lineRunes {
			head := string([]rune(line)[:lineRunes])
			cut := len(head)
			if ends := sentenceEnd.FindAllStringIndex(head, -1); len(ends) > 0 {
				cut = ends[len(ends)-1][1]
			} else if i := strings.LastIndexByte(head, ' '); i > 0 {
				cut = i + 1
			}
			out = append(out, strings.TrimSpace(line[:cut]))
			line = strings.TrimSpace(line[cut:])
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// splitParts divide le righe in parti che stanno in una chiamata; ogni parte è l'intervallo [da, a).
func splitParts(lines []string) [][2]int {
	var out [][2]int
	from, size := 0, 0
	for i, line := range lines {
		n := len([]rune(line))
		if size+n > partRunes && i > from {
			out = append(out, [2]int{from, i})
			from, size = i, 0
		}
		size += n
	}
	if from < len(lines) {
		out = append(out, [2]int{from, len(lines)})
	}
	return out
}

// plainWords riduce un testo a lettere e cifre minuscole separate da uno spazio; at dice da quale byte viene ogni byte.
func plainWords(s string) (plain string, at []int) {
	var b strings.Builder
	gap := false
	for i, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			gap = b.Len() > 0
			continue
		}
		if gap {
			b.WriteByte(' ')
			at = append(at, i)
			gap = false
		}
		before := b.Len()
		b.WriteRune(unicode.ToLower(r))
		for range b.Len() - before {
			at = append(at, i)
		}
	}
	return b.String(), at
}

// findQuote cerca le parole della citazione in una riga, senza badare a maiuscole e punteggiatura, e restituisce il
// passaggio com'è scritto nella fonte.
func findQuote(line, quote string) (string, bool) {
	want, _ := plainWords(quote)
	plain, at := plainWords(line)
	if len(want) < 8 {
		return "", false
	}
	i := strings.Index(" "+plain+" ", " "+want+" ")
	if i < 0 {
		return "", false
	}
	from, last := at[i], at[i+len(want)-1]
	end := last
	for j, r := range line[last:] {
		if j > 0 {
			break
		}
		end = last + len(string(r))
	}
	return line[from:end], true
}

// quoteIn cerca la citazione prima nelle righe indicate, poi nelle altre; restituisce il passaggio e la sua riga.
func quoteIn(lines []string, hints []int, quote string) (string, int, bool) {
	for _, n := range hints {
		if n >= 1 && n <= len(lines) {
			if q, ok := findQuote(lines[n-1], quote); ok {
				return q, n - 1, true
			}
		}
	}
	for i, line := range lines {
		if q, ok := findQuote(line, quote); ok {
			return q, i, true
		}
	}
	return "", 0, false
}

// momentAt è il minuto in cui comincia l'intervento di una trascrizione, se la riga o una delle precedenti lo dice.
func momentAt(lines []string, i int) string {
	for j := i; j >= 0 && j > i-6; j-- {
		if m := momentMark.FindStringSubmatch(lines[j]); m != nil {
			return m[1]
		}
	}
	return ""
}
