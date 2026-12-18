//go:build devtools

package fakeai

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Regole della regressione per rischio (internal/ai/regression.go): prima i casi falliti di
// recente, poi gli altri per punteggio; il motivo è «Da rieseguire: » più il primo motivo
// calcolato. In più cita un caso che non esiste, che Regia deve scartare.

var regCandRe = regexp.MustCompile(`(?m)^- (\S+) «.*» · punteggio (\d+) · (.*)$`)

func regressionRules(text string) Step {
	type cand struct {
		key, first string
		score      int
		failed     bool
	}
	var cs []cand
	for _, m := range regCandRe.FindAllStringSubmatch(blocks(text)["candidati"], -1) {
		n, _ := strconv.Atoi(m[2])
		first, _, _ := strings.Cut(m[3], "; ")
		cs = append(cs, cand{key: m[1], score: n, first: first, failed: strings.Contains(m[3], "fallito")})
	}
	sort.SliceStable(cs, func(a, b int) bool {
		if cs[a].failed != cs[b].failed {
			return cs[a].failed
		}
		return cs[a].score > cs[b].score
	})
	ordine := []map[string]string{}
	for _, c := range cs {
		ordine = append(ordine, map[string]string{"caso": c.key, "motivo": "Da rieseguire: " + c.first})
	}
	ordine = append(ordine, map[string]string{"caso": "NONCE-999", "motivo": "Caso inventato."})
	b, _ := json.Marshal(map[string]any{"ordine": ordine})
	return Step{Text: string(b)}
}
