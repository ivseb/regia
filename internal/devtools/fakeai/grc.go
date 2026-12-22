//go:build devtools

package fakeai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"regia/internal/ai"
)

// Regole del GRC assistito (internal/ai/grc.go): proposte di collegamento per parole in
// comune, bozze con la struttura chiesta (e una ricerca con gli strumenti, se ci sono), campi
// descrittivi della notifica DORA dai dati dell'incidente. Con «inventa» nei dati il finto cita
// apposta un controllo, un'evidenza o un requisito che non esistono, per provare i controlli di Regia.

var (
	grcCtrlRe  = regexp.MustCompile(`(?m)^- (\S+) · ([^·\n]+) · requisiti: (.*)\n(?:  (.*)\n)?`)
	grcEvRe    = regexp.MustCompile(`(?m)^- (\S+) · ([^·\n]+) · [^\n]*\n(?:  (.*)\n)?`)
	grcReqRe   = regexp.MustCompile(`(?m)^- ([a-z][a-z0-9_]*:[^·\n]+?) · `)
	grcTitleRe = regexp.MustCompile(`(?m)^titolo: (.+)$`)
	grcFieldRe = regexp.MustCompile(`(?m)^- (\d+\.\d+) · `)
	grcSrcRe   = regexp.MustCompile(`(?m)^(?:controllo|rischio|requisito normativo): (.+)$`)
	grcTlRe    = regexp.MustCompile(`(?m)^- [0-9-]+ [0-9:]+ · (contained|action|decision|update) · (.+)$`)
)

func words(s string) []string { return fwordRe.FindAllString(strings.ToLower(s), -1) }

func common(a []string, b string) int {
	n := 0
	seen := map[string]bool{}
	for _, w := range words(b) {
		if !seen[w] && slices.Contains(a, w) {
			n++
		}
		seen[w] = true
	}
	return n
}

func grcRules(req ai.Request) Step {
	first := req.Messages[0].Text
	last := req.Messages[len(req.Messages)-1]
	bl := blocks(first)
	switch {
	case strings.Contains(req.System, ai.GRCMapMarker):
		return grcMapRules(bl)
	case strings.Contains(req.System, ai.GRCDraftMarker):
		return grcDraftRules(req, bl, last)
	case strings.Contains(req.System, ai.GRCNoticeMarker):
		return grcNoticeRules(bl)
	}
	return Step{Text: "{}"}
}

// grcMapRules risponde alla mappatura: controlli per un'evidenza, oppure evidenze e mancanze per un controllo.
func grcMapRules(bl map[string]string) Step {
	out := map[string]any{}
	if ev, ok := bl["evidence"]; ok {
		out["controls"] = grcControlsFor(ev, bl)
	} else {
		out["evidence"], out["missing"] = grcEvidenceFor(bl)
	}
	b, _ := json.Marshal(out)
	return Step{Text: string(b)}
}

// grcControlsFor propone i controlli che condividono almeno due temi con l'evidenza.
func grcControlsFor(ev string, bl map[string]string) []any {
	w := words(ev)
	var items []any
	for _, m := range grcCtrlRe.FindAllStringSubmatch(bl["candidate_controls"]+"\n", -1) {
		n := common(w, m[2]+" "+m[3]+" "+m[4])
		if n >= 2 {
			cov := "partial"
			if n >= 3 {
				cov = "full"
			}
			items = append(items, map[string]string{"control": m[1], "coverage": cov, "reason": fmt.Sprintf("L'evidenza parla di %d temi del controllo.", n)})
		}
	}
	if strings.Contains(ev, "inventa") {
		items = append(items, map[string]string{"control": "GRC-999", "coverage": "full", "reason": "Controllo inventato."})
	}
	return items
}

// grcEvidenceFor propone le evidenze del controllo e le mancanze, con una voce inventata se il testo lo chiede.
func grcEvidenceFor(bl map[string]string) (items, missing []any) {
	ctrl := bl["control"]
	w := words(ctrl)
	for _, m := range grcEvRe.FindAllStringSubmatch(bl["candidate_evidence"]+"\n", -1) {
		if n := common(w, m[2]+" "+m[3]); n >= 2 {
			items = append(items, map[string]string{"evidence": m[1], "coverage": "partial", "reason": "Stesse parole del controllo."})
		}
	}
	if m := grcReqRe.FindStringSubmatch(ctrl); m != nil {
		missing = append(missing, map[string]string{"text": "Manca la prova del periodo in corso.", "requirement": strings.TrimSpace(m[1])})
	}
	if strings.Contains(ctrl, "inventa") {
		items = append(items, map[string]string{"evidence": "EVI-999", "coverage": "full", "reason": "Evidenza inventata."})
		missing = append(missing, map[string]string{"text": "Requisito inventato.", "requirement": "xyz:Art. 0"})
	}
	return items, missing
}

// grcDraftRules risponde alla bozza di policy o procedura: prima cerca, poi scrive con i riferimenti trovati.
func grcDraftRules(req ai.Request, bl map[string]string, last ai.Message) Step {
	src := bl["source"]
	title := ""
	if m := grcTitleRe.FindStringSubmatch(src); m != nil {
		title = strings.TrimSpace(m[1])
	}
	if len(req.Tools) > 0 && len(last.ToolResults) == 0 {
		if w := words(title); len(w) > 0 {
			return Step{Calls: []Call{{Name: "search", Input: map[string]any{"text": w[0]}}}}
		}
	}
	var refs []string
	if m := grcSrcRe.FindStringSubmatch(src); m != nil {
		refs = append(refs, strings.TrimSpace(m[1]))
	}
	for _, m := range grcReqRe.FindAllStringSubmatch(src, -1) {
		refs = append(refs, strings.TrimSpace(m[1]))
	}
	for _, msg := range req.Messages {
		for _, r := range msg.ToolResults {
			for _, m := range listRe.FindAllStringSubmatch(r.Content, -1) {
				if !slices.Contains(refs, m[1]) {
					refs = append(refs, m[1])
				}
			}
		}
	}
	if strings.Contains(src, "inventa") {
		refs = append(refs, "ZZZ-999")
	}
	var b strings.Builder
	if strings.Contains(req.System, "## Servizio, responsabile e reperibilità") {
		fmt.Fprintf(&b, "## Servizio, responsabile e reperibilità\n%s · responsabile da definire.\n\n## Passi\n1. Verifica lo stato del servizio.\n2. Esegui la procedura.\n\n", title)
	} else {
		fmt.Fprintf(&b, "## Scopo\nBozza di policy per «%s».\n\n## Ruoli e responsabilità\n| ruolo | responsabilità |\n|---|---|\n| Responsabile | da definire |\n\n## Frequenze e verifiche\n| attività | frequenza | evidenza attesa |\n|---|---|---|\n| Verifica | da definire | rapporto |\n\n", title)
	}
	b.WriteString("## Riferimenti\n")
	for _, r := range refs {
		b.WriteString("- " + r + "\n")
	}
	return Step{Text: b.String()}
}

// grcNoticeRules risponde alla notifica di incidente con i campi da scrivere, più due che Regia deve scartare.
func grcNoticeRules(bl map[string]string) Step {
	inc := bl["incident"]
	title := ""
	if m := grcTitleRe.FindStringSubmatch(inc); m != nil {
		title = strings.TrimSpace(m[1])
	}
	desc := ""
	if _, after, ok := strings.Cut(inc, "descrizione:\n"); ok {
		desc, _, _ = strings.Cut(after, "\n")
	}
	todo := map[string]bool{}
	for _, m := range grcFieldRe.FindAllStringSubmatch(bl["campi da scrivere"], -1) {
		todo[m[1]] = true
	}
	var items []any
	if todo["2.4"] {
		items = append(items, map[string]string{"num": "2.4", "value": strings.TrimSpace(title + ". " + desc)})
	}
	if todo["2.7"] {
		how := "staff"
		if strings.Contains(strings.ToLower(inc), "monitor") {
			how = "monitoring systems"
		}
		items = append(items, map[string]string{"num": "2.7", "value": how})
	}
	var acts []string
	for _, m := range grcTlRe.FindAllStringSubmatch(inc, -1) {
		acts = append(acts, strings.TrimSpace(m[2]))
	}
	if todo["3.33"] && len(acts) > 0 {
		items = append(items, map[string]string{"num": "3.33", "value": strings.Join(acts, "; ")})
	}
	// Campi che non sono da scrivere: Regia li deve scartare.
	items = append(items, map[string]string{"num": "2.2", "value": "2000-01-01T00:00:00Z"}, map[string]string{"num": "9.9", "value": "x"})
	b, _ := json.Marshal(map[string]any{"fields": items})
	return Step{Text: string(b)}
}
