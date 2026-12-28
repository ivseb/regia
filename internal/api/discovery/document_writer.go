package discovery

import (
	"strings"

	dai "regia/internal/ai/discovery"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/i18n"
)

// documentWriter scrive le parti del documento come testo formattato, così si leggono e si correggono allo stesso modo
// in Discovery, nella richiesta e in Word.
type documentWriter struct {
	lang  string
	cites func(...dai.DocumentRefs) []string
}

func (w documentWriter) say(key string) string { return i18n.T(w.lang, "discovery.document."+key) }

// content mette in fila le parti che hanno qualcosa da dire.
func (w documentWriter) content(d dai.Document) dsc.DocumentContent {
	out := dsc.DocumentContent{Parts: []dsc.DocumentPart{}, Apps: []dsc.DocumentApp{}}
	add := func(key, text string, refs ...dai.DocumentRefs) {
		if text != "" {
			out.Parts = append(out.Parts, dsc.DocumentPart{Key: key, Text: text, Cites: w.cites(refs...)})
		}
	}
	add(dsc.PartSummary, w.blocks("why", d.Why, "asked", d.Asked, "beyond", d.Beyond), d.SummaryRefs)
	scope := []string{}
	for _, half := range []struct {
		key   string
		items []string
	}{{"inside", d.Inside}, {"outside", d.Outside}} {
		if len(half.items) > 0 {
			scope = append(scope, "**"+w.say(half.key)+"**\n\n"+bullets(half.items))
		}
	}
	add(dsc.PartScope, strings.Join(scope, "\n\n"), d.ScopeRefs)
	add(dsc.PartAreas, bullets(d.Areas))
	settled := make([]string, len(d.Settled))
	for i, r := range d.Settled {
		settled[i] = r.Cells[0]
		if r.Cells[1] != "" {
			settled[i] += " (" + r.Cells[1] + ")"
		}
	}
	add(dsc.PartSettled, bullets(settled), refsOf(d.Settled)...)
	add(dsc.PartTimes, w.table(d.Times, "times.topic", "times.known", "times.missing"), refsOf(d.Times)...)
	add(dsc.PartDecide, w.table(d.Decide, "decide.question", "decide.who"), refsOf(d.Decide)...)
	add(dsc.PartLater, bullets(d.Later))
	add(dsc.PartGoals, w.table(d.Goals, "goals.measure", "goals.today", "goals.target"), refsOf(d.Goals)...)
	for _, a := range d.Apps {
		out.Apps = append(out.Apps, dsc.DocumentApp{ID: a.ID, Name: a.Name, Effect: a.Effect, Note: a.Note, Said: a.Said, Differs: a.Differs, Cites: w.cites(a.Refs)})
	}
	return out
}

func refsOf(rows []dai.DocumentRow) []dai.DocumentRefs {
	out := make([]dai.DocumentRefs, len(rows))
	for i, r := range rows {
		out[i] = r.Refs
	}
	return out
}

// blocks scrive coppie di nome e testo, saltando quelle vuote.
func (w documentWriter) blocks(pairs ...string) string {
	out := []string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			out = append(out, "**"+w.say(pairs[i])+"** "+plainText(pairs[i+1]))
		}
	}
	return strings.Join(out, "\n\n")
}

func bullets(items []string) string {
	out := make([]string, len(items))
	for i, x := range items {
		out[i] = "- " + plainText(x)
	}
	return strings.Join(out, "\n")
}

func (w documentWriter) table(rows []dai.DocumentRow, heads ...string) string {
	if len(rows) == 0 {
		return ""
	}
	line := func(cells []string) string { return "| " + strings.Join(cells, " | ") + " |" }
	names, rule := make([]string, len(heads)), make([]string, len(heads))
	for i, h := range heads {
		names[i], rule[i] = w.say(h), "---"
	}
	out := []string{line(names), line(rule)}
	for _, r := range rows {
		cells := make([]string, len(heads))
		for i := range heads {
			cells[i] = strings.ReplaceAll(plainText(r.Cells[i]), "|", "/")
		}
		out = append(out, line(cells))
	}
	return strings.Join(out, "\n")
}

// plainText toglie dal testo dell'AI ciò che diventerebbe un collegamento o un'immagine: nel documento entrano solo parole.
func plainText(s string) string { return strings.NewReplacer("](", "] (", "`", "'").Replace(s) }

// documentTitle è il nome di una parte: quello della sua chiave, o quello scritto da chi l'ha aggiunta.
func documentTitle(lang string, p dsc.DocumentPart) string {
	if p.Title != "" {
		return p.Title
	}
	return i18n.T(lang, "discovery.document.part."+p.Key)
}

// documentBody è tutto il documento in un testo solo, per la richiesta: le applicazioni stanno dopo il perimetro.
func documentBody(lang string, d dsc.RequestDocument) string {
	out := []string{}
	apps := func() {
		if len(d.Apps) == 0 {
			return
		}
		lines := make([]string, len(d.Apps))
		for i, a := range d.Apps {
			lines[i] = "- **" + plainText(a.Name) + "** (" + i18n.T(lang, "discovery.document.effect."+a.Effect) + ")"
			if text := strings.TrimSpace(a.Note + " " + a.Said); text != "" {
				lines[i] += ": " + plainText(strings.ReplaceAll(text, "\n", " "))
			}
		}
		out = append(out, "## "+i18n.T(lang, "discovery.document.part.apps")+"\n\n"+strings.Join(lines, "\n"))
	}
	shown := false
	for _, p := range d.Parts {
		if !shown && p.Key != dsc.PartSummary && p.Key != dsc.PartScope {
			apps()
			shown = true
		}
		out = append(out, "## "+documentTitle(lang, p)+"\n\n"+p.Text)
	}
	if !shown {
		apps()
	}
	return strings.Join(out, "\n\n")
}
