package i18n

import (
	"regexp"
	"strings"
)

// Frasi composte dal server e conservate in italiano (i motivi del gate, la lista della pipeline…): la
// riga nel database resta quella scritta quel giorno, e la pagina la mostra nella lingua di chi legge.
// Una frase è un modello con i segnaposto {a}: il valore trovato nell'italiano passa nell'inglese, dopo
// essere stato a sua volta tradotto se è una frase nota. Senza un modello che la riconosca resta l'italiano.

type phrase struct {
	re *regexp.Regexp // nil: il testo è fisso
	it string
	en string
}

var (
	fixedPhrases = map[string]string{}
	phrases      []phrase
	slotRe       = regexp.MustCompile(`\{(\w+)\}`)
)

// RegisterPhrases aggiunge coppie italiano-inglese. Tra due modelli che riconoscono lo stesso testo vale
// il primo: i più precisi vanno messi prima.
func RegisterPhrases(pairs [][2]string) {
	for _, p := range pairs {
		it, en := p[0], p[1]
		if it == "" || en == "" {
			panic("i18n: frase senza una delle due lingue: " + it + en)
		}
		if !slotRe.MatchString(it) {
			fixedPhrases[it] = en
			continue
		}
		var b strings.Builder
		b.WriteString(`(?s)^`)
		at := 0
		for _, m := range slotRe.FindAllStringSubmatchIndex(it, -1) {
			b.WriteString(regexp.QuoteMeta(it[at:m[0]]))
			if name := it[m[2]:m[3]]; strings.HasPrefix(name, "n") { // {n}, {n2}: solo numeri
				b.WriteString(`(?P<` + name + `>\d+)`)
			} else {
				b.WriteString(`(?P<` + name + `>.+?)`)
			}
			at = m[1]
		}
		b.WriteString(regexp.QuoteMeta(it[at:]) + `$`)
		phrases = append(phrases, phrase{re: regexp.MustCompile(b.String()), it: it, en: en})
	}
}

// Phrase è la frase nella lingua: prima una per una se sono più d'una e si riconoscono tutte, poi il testo
// intero, poi ciò che si riconosce. Il resto rimane com'è.
func Phrase(lang, it string) string {
	if lang != En || strings.TrimSpace(it) == "" {
		return it
	}
	parts, all := strings.SplitAfter(it, ". "), true
	for i, p := range parts {
		body := strings.TrimSuffix(p, " ")
		en, ok := phraseEn(body, 0)
		parts[i], all = en+p[len(body):], all && ok
	}
	if !all && len(parts) > 1 {
		if en, ok := phraseEn(it, 0); ok {
			return en
		}
	}
	return strings.Join(parts, "")
}

func phraseEn(it string, depth int) (string, bool) {
	if en, ok := fixedPhrases[it]; ok {
		return en, true
	}
	if en, ok := namesEn[it]; ok {
		return en, true
	}
	if depth > 8 {
		return it, false
	}
	for _, p := range phrases {
		m := p.re.FindStringSubmatch(it)
		if m == nil {
			continue
		}
		return slotRe.ReplaceAllStringFunc(p.en, func(slot string) string {
			if i := p.re.SubexpIndex(slot[1 : len(slot)-1]); i >= 0 {
				return valueEn(m[i], depth+1)
			}
			return slot
		}), true
	}
	return it, false
}

// valueEn traduce il valore di un segnaposto: una frase nota, o un elenco voce per voce.
func valueEn(v string, depth int) string {
	if en, ok := phraseEn(v, depth); ok {
		return en
	}
	for _, sep := range []string{"; ", ", "} {
		if strings.Contains(v, sep) {
			items := strings.Split(v, sep)
			for i, x := range items {
				items[i] = valueEn(x, depth+1)
			}
			return strings.Join(items, sep)
		}
	}
	return v
}
