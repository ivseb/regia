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
	var casi []map[string]any
	add := func(title, reason, conf string, steps []map[string]string) {
		casi = append(casi, map[string]any{"titolo": title, "precondizioni": "Utente collegato con i permessi della story.",
			"passi": steps, "motivo": reason, "confidenza": conf})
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
			add("Verifica: "+crit, "Criterio di accettazione: "+crit, "alta", []map[string]string{
				{"azione": "Prepara la situazione descritta dal criterio", "atteso": "La situazione è pronta", "dati": ""},
				{"azione": "Esegui l'operazione della story", "atteso": crit, "dati": "dati di prova"},
			})
		}
	}
	for _, m := range tcBugRe.FindAllStringSubmatch(bl["collegati"], -1) {
		add("Regressione "+m[1]+": "+m[2], "Il bug "+m[1]+" non deve ripresentarsi.", "media", []map[string]string{
			{"azione": "Ripeti i passi del bug " + m[1], "atteso": "Il difetto non si presenta", "dati": ""},
		})
	}
	if len(casi) == 0 {
		if m := tcStoryRe.FindStringSubmatch(story); m != nil {
			add("Funziona: "+m[2], "Dal titolo della story "+m[1]+".", "bassa", []map[string]string{
				{"azione": "Esegui l'operazione descritta dalla story", "atteso": "L'operazione riesce", "dati": ""},
			})
		}
	}
	if m := tcExistingRe.FindStringSubmatch(bl["casi_esistenti"]); m != nil {
		add(strings.ToUpper(m[2]), "Doppione di un caso esistente.", "alta", []map[string]string{{"azione": "Ripeti", "atteso": "Uguale", "dati": ""}})
	}
	add("Caso senza passi", "Da scartare.", "bassa", []map[string]string{})
	b, _ := json.Marshal(map[string]any{"casi": casi})
	return Step{Text: string(b)}
}
