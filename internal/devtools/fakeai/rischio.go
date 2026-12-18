//go:build devtools

package fakeai

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Regole della categoria di rischio proposta all'invio (internal/ai/submit.go): la prima categoria
// il cui nome compare nel testo della richiesta, con il motivo. Se la richiesta contiene
// «inventa», propone apposta una categoria che non è nell'elenco (Regia deve scartarla); se nessun
// nome compare, nessuna categoria.

var riskCatRe = regexp.MustCompile(`(?m)^- (.+)$`)

func riskRules(text string) Step {
	bl := blocks(text)
	req := strings.ToLower(bl["richiesta"])
	out := map[string]string{"categoria": "", "motivo": ""}
	if strings.Contains(req, "inventa") {
		out = map[string]string{"categoria": "Rischio inventato", "motivo": "Categoria che non esiste."}
	} else {
		for _, m := range riskCatRe.FindAllStringSubmatch(bl["categorie"], -1) {
			name := strings.TrimSpace(m[1])
			if name != "" && strings.Contains(req, strings.ToLower(name)) {
				out = map[string]string{"categoria": name, "motivo": "La richiesta parla di «" + strings.ToLower(name) + "»."}
				break
			}
		}
	}
	b, _ := json.Marshal(out)
	return Step{Text: string(b)}
}
