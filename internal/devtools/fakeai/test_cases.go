//go:build devtools

package fakeai

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Regole dei casi di test dalla story (internal/ai/testcases.go): un caso per ogni criterio di
// accettazione (righe che iniziano con «-», «*» o un numero), con due passi e confidenza alta; un
// caso per ogni bug collegato (regressione, confidenza media); senza criteri né bug, un caso dal
// titolo della story (confidenza bassa). In più ripropone il titolo del primo caso esistente e un
// caso senza passi, che Regia deve scartare.

var (
	tcStoryRe    = regexp.MustCompile(`(?m)^story: (\S+) «(.*)» · fase:`)
	tcBugRe      = regexp.MustCompile(`(?m)^- bug (\S+) «(.*)» · fase:`)
	tcExistingRe = regexp.MustCompile(`(?m)^- (\S+) «(.*)»$`)
	tcBulletRe   = regexp.MustCompile(`^(?:[-*]|\d+[.)])\s+(.+)$`)
)

func testCasesRules(text string) Step {
	bl := blocks(text)
	story := bl["story"]
	var cases []map[string]any
	add := func(title, reason, conf string, steps []map[string]string) {
		cases = append(cases, map[string]any{"title": title, "preconditions": "Utente collegato con i permessi della story.",
			"steps": steps, "reason": reason, "confidence": conf})
	}
	if _, after, ok := strings.Cut(story, "criteri di accettazione:\n"); ok {
		for _, line := range strings.Split(after, "\n") {
			if !strings.HasPrefix(line, "  ") {
				break
			}
			m := tcBulletRe.FindStringSubmatch(strings.TrimSpace(line))
			if m == nil {
				continue
			}
			crit := strings.TrimSpace(m[1])
			add("Verifica: "+crit, "Criterio di accettazione: "+crit, "high", []map[string]string{
				{"action": "Prepara la situazione descritta dal criterio", "expected": "La situazione è pronta", "data": ""},
				{"action": "Esegui l'operazione della story", "expected": crit, "data": "dati di prova"},
			})
		}
	}
	for _, m := range tcBugRe.FindAllStringSubmatch(bl["collegati"], -1) {
		add("Regressione "+m[1]+": "+m[2], "Il bug "+m[1]+" non deve ripresentarsi.", "medium", []map[string]string{
			{"action": "Ripeti i passi del bug " + m[1], "expected": "Il difetto non si presenta", "data": ""},
		})
	}
	if len(cases) == 0 {
		if m := tcStoryRe.FindStringSubmatch(story); m != nil {
			add("Funziona: "+m[2], "Dal titolo della story "+m[1]+".", "low", []map[string]string{
				{"action": "Esegui l'operazione descritta dalla story", "expected": "L'operazione riesce", "data": ""},
			})
		}
	}
	if m := tcExistingRe.FindStringSubmatch(bl["casi_esistenti"]); m != nil {
		add(strings.ToUpper(m[2]), "Doppione di un caso esistente.", "high", []map[string]string{{"action": "Ripeti", "expected": "Uguale", "data": ""}})
	}
	add("Caso senza passi", "Da scartare.", "low", []map[string]string{})
	b, _ := json.Marshal(map[string]any{"cases": cases})
	return Step{Text: string(b)}
}
