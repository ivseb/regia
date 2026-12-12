package engine

import "strings"

// Phrase rende la condizione a parole per chi non configura (K13): «CVE critiche in produzione è 0»
// invece di «cve_critiche_produzione: 0». names dà il nome leggibile dei fatti (FactNames); un fatto
// senza nome resta con la chiave, con gli spazi al posto dei trattini bassi. In italiano: le frasi dei
// motivi del gate passano poi dal catalogo delle frasi per l'inglese.
func (c Condition) Phrase(names map[string]string) string {
	if len(c.alts) == 0 {
		return "sempre"
	}
	alts := make([]string, 0, len(c.alts))
	for _, alt := range c.alts {
		parts := make([]string, 0, len(alt))
		for _, cl := range alt {
			parts = append(parts, cl.phrase(names))
		}
		alts = append(alts, strings.Join(parts, " e "))
	}
	return strings.Join(alts, " oppure ")
}

func (cl clause) phrase(names map[string]string) string {
	name := names[cl.key]
	if name == "" {
		name = strings.ReplaceAll(cl.key, "_", " ")
	}
	// Il nome lungo dei fatti ha spesso una spiegazione fra parentesi: nella frase basta il nome.
	if i := strings.Index(name, " ("); i > 0 {
		name = name[:i]
	}
	vals := make([]string, 0, len(cl.values))
	for _, m := range cl.values {
		if m.ref != "" {
			other := names[m.ref]
			if other == "" {
				other = strings.ReplaceAll(m.ref, "_", " ")
			}
			if i := strings.Index(other, " ("); i > 0 {
				other = other[:i]
			}
			switch m.op {
			case "gt":
				vals = append(vals, "più di "+other)
			case "ge":
				vals = append(vals, "almeno "+other)
			case "lt":
				vals = append(vals, "meno di "+other)
			case "le":
				vals = append(vals, "al massimo "+other)
			default:
				vals = append(vals, other)
			}
			continue
		}
		switch m.op {
		case "present":
			vals = append(vals, "presente")
		case "absent":
			vals = append(vals, "assente")
		case "bool":
			if m.b {
				vals = append(vals, "sì")
			} else {
				vals = append(vals, "no")
			}
		case "gt":
			vals = append(vals, "più di "+m.raw)
		case "ge":
			vals = append(vals, "almeno "+m.raw)
		case "lt":
			vals = append(vals, "meno di "+m.raw)
		case "le":
			vals = append(vals, "al massimo "+m.raw)
		default:
			vals = append(vals, m.raw)
		}
	}
	verb := "è"
	if cl.negate {
		verb = "non è"
	}
	return name + " " + verb + " " + strings.Join(vals, " o ")
}
