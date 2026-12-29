package discovery

import (
	"slices"
	"strings"

	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/clip"
	"regia/internal/platform/i18n"
)

// Come il documento diventa una richiesta: ogni campo di testo dice quali pezzi raccoglie (settings.from_discovery), le
// cose da decidere diventano domande e il resto è la descrizione. Un pezzo che nessuno raccoglie non si perde mai.

// documentPiece è un pezzo di una parte del documento: con la sua chiave lo si assegna a un campo.
type documentPiece struct{ key, title, text string }

// halves sono i pezzi delle parti che ne hanno più d'uno, con il nome che li apre in grassetto.
var halves = map[string][]string{dsc.PartSummary: {"why", "asked", "beyond"}, dsc.PartScope: {"inside", "outside"}}

// piecesOf divide una parte nei suoi pezzi. Se una persona l'ha riscritta senza i nomi in grassetto resta un pezzo solo:
// il perché per «In breve», ciò che è dentro per «Che cosa si chiede».
func piecesOf(lang string, p dsc.DocumentPart) []documentPiece {
	keys := halves[p.Key]
	if len(keys) == 0 || p.Title != "" {
		return []documentPiece{{p.Key, documentTitle(lang, p), p.Text}}
	}
	type mark struct {
		key       string
		from, end int
	}
	marks := []mark{}
	for _, k := range keys {
		for _, l := range []string{lang, "it", "en"} {
			head := "**" + i18n.T(l, "discovery.document."+k) + "**"
			if i := strings.Index("\n"+p.Text, "\n"+head); i >= 0 {
				marks = append(marks, mark{k, i, i + len(head)})
				break
			}
		}
	}
	slices.SortFunc(marks, func(a, b mark) int { return a.from - b.from })
	if len(marks) == 0 || strings.TrimSpace(p.Text[:marks[0].from]) != "" {
		marks = append([]mark{{key: keys[0]}}, marks...)
	}
	out := []documentPiece{}
	for i, m := range marks {
		end := len(p.Text)
		if i+1 < len(marks) {
			end = marks[i+1].from
		}
		if text := strings.TrimSpace(p.Text[m.end:end]); text != "" {
			title := strings.TrimSuffix(i18n.T(lang, "discovery.document."+m.key), ".")
			if j := slices.IndexFunc(out, func(x documentPiece) bool { return x.key == m.key }); j >= 0 {
				out[j].text += "\n\n" + text
				continue
			}
			out = append(out, documentPiece{m.key, title, text})
		}
	}
	return out
}

// requestParts è il documento distribuito fra la descrizione, i campi e le domande di una richiesta.
type requestParts struct {
	body      string
	fields    map[string]string
	questions []dsc.ProposalQuestion
}

// splitDocument distribuisce il documento secondo i campi del tipo «richiesta». Un pezzo va al primo campo che lo
// raccoglie; una parte che nessuno raccoglie resta intera nella descrizione, con il suo nome.
func splitDocument(lang string, d dsc.RequestDocument, fields []engine.FieldView) requestParts {
	owner := map[string]string{}
	for _, f := range fields {
		for _, k := range f.Settings.FromDiscovery {
			if _, taken := owner[k]; !taken {
				owner[k] = f.Key
			}
		}
	}
	parts := slices.Clone(d.Parts)
	if len(d.Apps) > 0 {
		at := slices.IndexFunc(parts, func(p dsc.DocumentPart) bool { return p.Key != dsc.PartSummary && p.Key != dsc.PartScope })
		if at < 0 {
			at = len(parts)
		}
		parts = slices.Insert(parts, at, dsc.DocumentPart{Key: "apps", Text: appsText(lang, d.Apps)})
	}
	out, body, byField := requestParts{fields: map[string]string{}}, []string{}, map[string][]documentPiece{}
	for _, p := range parts {
		if p.Key == dsc.PartDecide {
			out.questions = questionsOf(p.Text)
			continue
		}
		pieces := piecesOf(lang, p)
		left := slices.DeleteFunc(slices.Clone(pieces), func(x documentPiece) bool {
			f, taken := owner[x.key]
			if taken {
				byField[f] = append(byField[f], x)
			}
			return taken
		})
		// Il perché apre la descrizione senza titolo: è la descrizione stessa.
		if len(body) == 0 && len(left) > 0 && left[0].key == "why" {
			body, left = append(body, left[0].text), left[1:]
		} else if len(left) == len(pieces) && len(left) > 0 {
			body = append(body, "## "+documentTitle(lang, p)+"\n\n"+p.Text)
			continue
		}
		for _, x := range left {
			body = append(body, "## "+x.title+"\n\n"+x.text)
		}
	}
	for f, pieces := range byField {
		out.fields[f] = joinPieces(pieces)
	}
	out.body = strings.Join(body, "\n\n")
	return out
}

// joinPieces mette più pezzi nello stesso campo, ciascuno con il suo nome; uno solo non ne ha bisogno.
func joinPieces(pieces []documentPiece) string {
	if len(pieces) == 1 {
		return pieces[0].text
	}
	out := make([]string, len(pieces))
	for i, x := range pieces {
		out[i] = "**" + x.title + "**\n\n" + x.text
	}
	return strings.Join(out, "\n\n")
}

// questionsOf legge le cose da decidere: una riga di tabella è una domanda con chi risponde; se una persona ha riscritto
// la parte a parole sue, ogni riga è una domanda.
func questionsOf(text string) (out []dsc.ProposalQuestion) {
	header := true
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		q := dsc.ProposalQuestion{}
		if strings.HasPrefix(line, "|") {
			cells := strings.Split(strings.Trim(line, "|"), "|")
			first := strings.TrimSpace(cells[0])
			if header || strings.Trim(first, "-: ") == "" {
				header = false
				continue
			}
			q.Question = first
			if len(cells) > 1 {
				q.Who = strings.TrimSpace(cells[1])
			}
		} else {
			q.Question = strings.TrimSpace(strings.TrimLeft(line, "-*•"))
		}
		q.Question, q.Who = clip.Runes(q.Question, dsc.MaxQuestion), clip.Runes(q.Who, dsc.MaxWho)
		if q.Question != "" && len(out) < dsc.MaxQuestions {
			out = append(out, q)
		}
	}
	return out
}
