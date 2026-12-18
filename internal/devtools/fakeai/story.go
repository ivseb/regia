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
		out = append(out, map[string]any{"title": "Come cliente voglio " + lowerFirst(item), "description": "Dalla descrizione dell'epic.",
			"criteria": []string{item + " funziona come descritto", "In caso di errore compare un messaggio chiaro"},
			"points":   3, "reason": "Punto dell'epic: " + item, "confidence": "high"})
	}
	if m := stAppRe.FindStringSubmatch(bl["applications"]); m != nil {
		out = append(out, map[string]any{"title": "Adeguare " + m[2], "description": "L'applicazione " + m[1] + " è coinvolta dall'epic.",
			"criteria": "1. Le funzioni esistenti di " + m[2] + " continuano a funzionare\n2. Il rilascio è documentato",
			"points":   "5", "reason": "Applicazione coinvolta " + m[1] + ".", "confidence": "medium"})
	}
	if len(out) == 0 {
		if m := stEpicRe.FindStringSubmatch(bl["epic"]); m != nil {
			out = append(out, map[string]any{"title": m[2], "description": "Dal titolo dell'epic " + m[1] + ".",
				"criteria": []string{"La funzione descritta dall'epic è disponibile"}, "reason": "Dal titolo.", "confidence": "low"})
		}
	}
	if m := stExistingRe.FindStringSubmatch(bl["existing_stories"]); m != nil {
		out = append(out, map[string]any{"title": "Come cliente voglio " + strings.ToUpper(m[2]), "description": "Doppione.",
			"criteria": []string{"Uguale"}, "reason": "Doppione di " + m[1] + ".", "confidence": "high"})
	}
	out = append(out, map[string]any{"title": "Story senza criteri", "description": "Da scartare.", "criteria": []string{}, "confidence": "low"})
	b, _ := json.Marshal(map[string]any{"stories": out})
	return Step{Text: string(b)}
}
