//go:build devtools

package fakeai

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Regole degli impatti proposti dalla richiesta (internal/ai/impacts.go): le applicazioni che
// compongono un asset citato (fonte «asset», confidenza alta), quelle impattate dalle richieste
// simili (fonte «similar», alta), quelle il cui nome ha una parola di almeno cinque lettere nel
// testo della richiesta (fonti «text» e «catalog», «high» che Regia riporta a «medium»), quelle
// che dipendono da una già proposta (solo «dependencies», che Regia scarta). In più ripropone la
// prima applicazione già impattata e una che non esiste (APP-999): Regia deve scartarle.

var (
	impCatRe     = regexp.MustCompile(`(?m)^- (\S+) «(.*?)»(.*)$`)
	impAssetRe   = regexp.MustCompile(`(?m)^- (.*?) → (.*)$`)
	impSimilarRe = regexp.MustCompile(`(?m)^  impatti: (.*)$`)
	impDepsRe    = regexp.MustCompile(`dipende da: ([^·]+)`)
)

func impactsRules(text string) Step {
	bl := blocks(text)
	var out []map[string]any
	seen := map[string]bool{}
	add := func(key, reason, conf string, sources ...string) {
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, map[string]any{"application": key, "reason": reason, "sources": sources, "change_kind": "change", "confidence": conf})
	}
	firstKey := func(part string) string {
		k, _, _ := strings.Cut(strings.TrimSpace(part), " ")
		return k
	}
	for _, m := range impAssetRe.FindAllStringSubmatch(bl["cited_assets"], -1) {
		for _, part := range strings.Split(m[2], "; ") {
			if k := firstKey(part); k != "" {
				add(k, "L'asset citato «"+m[1]+"» la comprende.", "high", "asset")
			}
		}
	}
	for _, m := range impSimilarRe.FindAllStringSubmatch(bl["similar_requests"], -1) {
		for _, part := range strings.Split(m[1], "; ") {
			if k := firstKey(part); k != "" {
				add(k, "Le richieste simili l'hanno impattata.", "high", "similar")
			}
		}
	}
	req := strings.ToLower(bl["request"])
	cat := impCatRe.FindAllStringSubmatch(bl["catalog"], -1)
	for _, m := range cat {
		for _, w := range strings.Fields(strings.ToLower(m[2])) {
			if len([]rune(w)) >= 5 && strings.Contains(req, w) {
				add(m[1], "La richiesta parla di «"+w+"».", "high", "text", "catalog")
				break
			}
		}
	}
	for _, m := range cat {
		if d := impDepsRe.FindStringSubmatch(m[3]); d != nil {
			for _, k := range strings.Split(d[1], ", ") {
				if seen[strings.TrimSpace(k)] {
					add(m[1], "Dipende da "+strings.TrimSpace(k)+".", "low", "dependencies")
					break
				}
			}
		}
	}
	if m := impCatRe.FindStringSubmatch(bl["already_impacted"]); m != nil {
		out = append(out, map[string]any{"application": m[1], "reason": "Già impattata.", "sources": []string{"text"}, "confidence": "high"})
	}
	out = append(out, map[string]any{"application": "APP-999", "reason": "Applicazione inventata.", "sources": []string{"catalog"}, "confidence": "medium"})
	b, _ := json.Marshal(map[string]any{"impacts": out})
	return Step{Text: string(b)}
}

var impRequirementsRe = regexp.MustCompile(`(?s)Requisiti di business:\n(.*?)(?:\n\S|$)`)

// impactChangesRules risponde con una modifica per ogni requisito della richiesta; senza requisiti l'elenco è vuoto.
func impactChangesRules(text string) Step {
	out := []string{}
	if m := impRequirementsRe.FindStringSubmatch(blocks(text)["request"]); m != nil {
		for _, l := range strings.Split(m[1], "\n") {
			if l = strings.TrimLeft(l, "- "); l != "" {
				out = append(out, "Fare in modo che valga: "+l)
			}
		}
	}
	b, _ := json.Marshal(struct {
		Changes []string `json:"changes"`
	}{out})
	return Step{Text: string(b)}
}
