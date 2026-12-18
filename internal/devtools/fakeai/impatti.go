//go:build devtools

package fakeai

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Regole degli impatti proposti dalla richiesta (internal/ai/impacts.go): le applicazioni che
// compongono un asset citato (fonte «asset», confidenza alta), quelle impattate dalle richieste
// simili (fonte «simili», alta), quelle il cui nome ha una parola di almeno cinque lettere nel
// testo della richiesta (fonti «testo» e «catalogo», «alta» che Regia riporta a media), quelle
// che dipendono da una già proposta (solo «dipendenze», che Regia scarta). In più ripropone la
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
	add := func(key, reason, conf string, fonti ...string) {
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, map[string]any{"applicazione": key, "motivo": reason, "fonti": fonti, "intervento": "change", "confidenza": conf})
	}
	firstKey := func(part string) string {
		k, _, _ := strings.Cut(strings.TrimSpace(part), " ")
		return k
	}
	for _, m := range impAssetRe.FindAllStringSubmatch(bl["asset_citati"], -1) {
		for _, part := range strings.Split(m[2], "; ") {
			if k := firstKey(part); k != "" {
				add(k, "L'asset citato «"+m[1]+"» la comprende.", "alta", "asset")
			}
		}
	}
	for _, m := range impSimilarRe.FindAllStringSubmatch(bl["richieste_simili"], -1) {
		for _, part := range strings.Split(m[1], "; ") {
			if k := firstKey(part); k != "" {
				add(k, "Le richieste simili l'hanno impattata.", "alta", "simili")
			}
		}
	}
	req := strings.ToLower(bl["richiesta"])
	cat := impCatRe.FindAllStringSubmatch(bl["catalogo"], -1)
	for _, m := range cat {
		for _, w := range strings.Fields(strings.ToLower(m[2])) {
			if len([]rune(w)) >= 5 && strings.Contains(req, w) {
				add(m[1], "La richiesta parla di «"+w+"».", "alta", "testo", "catalogo")
				break
			}
		}
	}
	for _, m := range cat {
		if d := impDepsRe.FindStringSubmatch(m[3]); d != nil {
			for _, k := range strings.Split(d[1], ", ") {
				if seen[strings.TrimSpace(k)] {
					add(m[1], "Dipende da "+strings.TrimSpace(k)+".", "bassa", "dipendenze")
					break
				}
			}
		}
	}
	if m := impCatRe.FindStringSubmatch(bl["gia_impattate"]); m != nil {
		out = append(out, map[string]any{"applicazione": m[1], "motivo": "Già impattata.", "fonti": []string{"testo"}, "confidenza": "alta"})
	}
	out = append(out, map[string]any{"applicazione": "APP-999", "motivo": "Applicazione inventata.", "fonti": []string{"catalogo"}, "confidenza": "media"})
	b, _ := json.Marshal(map[string]any{"impatti": out})
	return Step{Text: string(b)}
}
