//go:build devtools

package fakeai

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Regole delle story dall'epic (internal/ai/stories.go): una story «Come cliente voglio …» per
// ogni riga d'elenco della descrizione dell'epic (criteri come elenco, 3 punti, confidenza alta);
// una story «Adeguare …» per la prima applicazione coinvolta (criteri come testo numerato, punti
// come testo «5», confidenza media); senza elenco né applicazioni, una story dal titolo dell'epic
// (confidenza bassa). In più ripropone la prima story esistente con altre parole e una story senza
// criteri: Regia deve scartarle.

var (
	stEpicRe     = regexp.MustCompile(`(?m)^epic: (\S+) «(.*)» · fase:`)
	stAppRe      = regexp.MustCompile(`(?m)^- (\S+) «(.*?)»`)
	stExistingRe = regexp.MustCompile(`(?m)^- (\S+) «(.*)» · fase:`)
)

func storiesRules(text string) Step {
	bl := blocks(text)
	var out []map[string]any
	lowerFirst := func(s string) string {
		if s == "" {
			return s
		}
		r := []rune(s)
		return strings.ToLower(string(r[0])) + string(r[1:])
	}
	for _, line := range strings.Split(bl["epic"], "\n") {
		if !strings.HasPrefix(line, "  - ") {
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(line, "  - "))
		out = append(out, map[string]any{"titolo": "Come cliente voglio " + lowerFirst(item), "descrizione": "Dalla descrizione dell'epic.",
			"criteri": []string{item + " funziona come descritto", "In caso di errore compare un messaggio chiaro"},
			"punti":   3, "motivo": "Punto dell'epic: " + item, "confidenza": "alta"})
	}
	if m := stAppRe.FindStringSubmatch(bl["applicazioni"]); m != nil {
		out = append(out, map[string]any{"titolo": "Adeguare " + m[2], "descrizione": "L'applicazione " + m[1] + " è coinvolta dall'epic.",
			"criteri": "1. Le funzioni esistenti di " + m[2] + " continuano a funzionare\n2. Il rilascio è documentato",
			"punti":   "5", "motivo": "Applicazione coinvolta " + m[1] + ".", "confidenza": "media"})
	}
	if len(out) == 0 {
		if m := stEpicRe.FindStringSubmatch(bl["epic"]); m != nil {
			out = append(out, map[string]any{"titolo": m[2], "descrizione": "Dal titolo dell'epic " + m[1] + ".",
				"criteri": []string{"La funzione descritta dall'epic è disponibile"}, "motivo": "Dal titolo.", "confidenza": "bassa"})
		}
	}
	if m := stExistingRe.FindStringSubmatch(bl["story_esistenti"]); m != nil {
		out = append(out, map[string]any{"titolo": "Come cliente voglio " + strings.ToUpper(m[2]), "descrizione": "Doppione.",
			"criteri": []string{"Uguale"}, "motivo": "Doppione di " + m[1] + ".", "confidenza": "alta"})
	}
	out = append(out, map[string]any{"titolo": "Story senza criteri", "descrizione": "Da scartare.", "criteri": []string{}, "confidenza": "bassa"})
	b, _ := json.Marshal(map[string]any{"story": out})
	return Step{Text: string(b)}
}
