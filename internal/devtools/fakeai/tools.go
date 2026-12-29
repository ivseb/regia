//go:build devtools

package fakeai

import (
	"regexp"
	"strings"

	"regia/internal/ai"
)

// itemsRe riconosce gli elementi scelti dalla persona, che arrivano prima della domanda.
var itemsRe = regexp.MustCompile(`(?s)^Gli elementi di cui stiamo parlando.*</data>\n\n`)

// itemsRules risponde quando si parla di elementi scelti: «tiriamo le somme» prepara un commento
// sul primo, ogni altra frase senza una chiave ragiona su tutti. Restituisce anche la domanda senza
// gli elementi, per le altre regole.
func itemsRules(q string) (Step, string, bool) {
	block := itemsRe.FindString(q)
	if block == "" {
		return Step{}, q, false
	}
	q = strings.TrimSpace(strings.TrimPrefix(q, block))
	items := readRe.FindAllStringSubmatch(block, -1)
	if len(items) == 0 || commentRe.MatchString(q) || keyRe.MatchString(q) {
		return Step{}, q, false
	}
	if strings.HasPrefix(strings.ToLower(q), "tiriamo le somme") {
		return Step{}, "commenta " + items[0][1] + ": Deciso, si parte a ottobre.", false
	}
	names := make([]string, 0, len(items))
	for _, m := range items {
		names = append(names, m[1]+" «"+strings.TrimSpace(m[2])+"»")
	}
	return Step{Text: "Parliamo di " + strings.Join(names, " e ") + ". Che cosa avete in mente?"}, q, true
}

// toolRules risponde ai messaggi che usano gli strumenti: riassume i risultati arrivati, oppure sceglie lo strumento dal testo.
func toolRules(req ai.Request) Step {
	last := req.Messages[len(req.Messages)-1]
	if len(last.ToolResults) > 0 {
		return toolResultsReply(last.ToolResults)
	}
	step, q, ok := itemsRules(strings.TrimSpace(last.Text))
	if ok {
		return step
	}
	if len(req.Tools) == 0 {
		return Step{Text: "Bozza (senza strumenti): " + q}
	}
	if m := commentRe.FindStringSubmatch(q); m != nil {
		return Step{Calls: []Call{{Name: "comment", Input: map[string]any{"element": m[1], "text": strings.TrimSpace(m[2])}}}}
	}
	if k := keyRe.FindString(q); k != "" {
		return callStep("read", "element", k)
	}
	if name, ok := strings.CutPrefix(q, "Che cosa sappiamo di "); ok && hasTool(req, "discovery") {
		return callStep("discovery", "discovery", strings.Trim(name, "«»?. "))
	}
	words := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(q, "cerca "), "Cerca "))
	return callStep("search", "text", words)
}

// toolResultsReply riassume i risultati degli strumenti: proposta preparata, elementi trovati o errori.
func toolResultsReply(results []ai.ToolResult) Step {
	var found, errs, props []string
	for _, r := range results {
		switch {
		case r.IsError:
			errs = append(errs, r.Content)
		case strings.HasPrefix(r.Content, "Proposta preparata"):
			props = append(props, r.Content)
		case strings.HasPrefix(r.Content, `<data source="discovery: `):
			return Step{Text: discoverySummary(r.Content)}
		default:
			for _, m := range listRe.FindAllStringSubmatch(r.Content, -1) {
				found = append(found, m[1]+" «"+strings.TrimSpace(m[2])+"»")
			}
			for _, m := range readRe.FindAllStringSubmatch(r.Content, -1) {
				found = append(found, m[1]+" «"+strings.TrimSpace(m[2])+"»")
			}
		}
	}
	switch {
	case len(props) > 0:
		return Step{Text: "Ho preparato la proposta: confermala o rifiutala qui sotto."}
	case len(found) > 0:
		// In Markdown, come i modelli veri: il pannello lo rende (grassetto, elenco).
		return Step{Text: "Ho **trovato**:\n\n- " + strings.Join(found, "\n- ")}
	case len(errs) > 0:
		return Step{Text: "Non ci sono riuscito: " + strings.Join(errs, "; ")}
	}
	return Step{Text: "Non ho trovato elementi che corrispondono."}
}
