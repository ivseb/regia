package discovery

import (
	"slices"
	"strings"
	"time"

	dai "regia/internal/ai/discovery"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/i18n"
)

// maxClosed limita le cose già chiuse che si confrontano: si tengono le ultime.
const maxClosed = 120

// closedItem è una cosa su cui una persona ha già detto la sua: ID è la voce del quadro, vuoto per una decisione. Waits
// è vero se la voce sta ancora nel quadro con ciò che ne ha detto la persona.
type closedItem struct {
	dai.PictureClosed
	ID, Kind string
	At       time.Time
	Waits    bool
}

// closedItems mette insieme decisioni e voci segnate. Si parte dai segni e non dal quadro di prima, perché una domanda
// mandata a qualcuno può essere già uscita dal quadro con altre parole.
func closedItems(marks []dsc.PictureItem, decisions []dsc.Decision) []closedItem {
	var out []closedItem
	for _, d := range decisions {
		if d.Chosen != nil {
			c := closedItem{PictureClosed: dai.PictureClosed{State: dai.ClosedDecided, Text: d.Question, Answer: d.Options[*d.Chosen].Text}, Kind: "conflict", At: d.At}
			if d.DecidedAt != nil {
				c.At = *d.DecidedAt
			}
			out = append(out, c)
		}
	}
	for _, m := range marks {
		// Un disaccordo deciso è già fra le decisioni.
		if m.Kind == "conflict" && m.Mark == "done" {
			continue
		}
		c := closedItem{PictureClosed: dai.PictureClosed{State: closedState(m), Text: m.Text, Answer: m.Answer, Fact: m.Kind == "known"}, ID: m.ID, Kind: m.Kind, Waits: !settledMark(m)}
		if m.MarkedAt != nil {
			c.At = *m.MarkedAt
		}
		out = append(out, c)
	}
	return out[max(0, len(out)-maxClosed):]
}

func closedState(m dsc.PictureItem) string {
	switch {
	case m.Mark == "dropped":
		return dai.ClosedDropped
	case m.Kind == "gap" && m.Mark == "done":
		return dai.ClosedAnswered
	case m.Mark == "asked" || m.Kind == "gap":
		return dai.ClosedAsked
	case m.Kind == "known":
		return dai.ClosedCorrected
	}
	return dai.ClosedConfirmed
}

// withoutRepeats toglie dal quadro nuovo ciò che ripete una cosa già chiusa, e dice quante voci erano. Se il confronto non
// riesce il quadro si tiene com'è: una domanda in più è meglio di un quadro perso.
func (r *pictureRun) withoutRepeats(found dai.Picture) (dai.Picture, int) {
	facts := slices.ContainsFunc(r.closed, func(c closedItem) bool { return c.Fact })
	said := map[string]bool{}
	list := make([]dai.PictureClosed, len(r.closed))
	for i, c := range r.closed {
		list[i], said[c.ID] = c.PictureClosed, true
	}
	var fresh []dai.PictureItem
	var at []int
	for i, x := range found.Items {
		// Una voce che continua una già segnata porta con sé ciò che ne ha detto la persona.
		if (x.Was == "" || !said[x.Was]) && (x.Kind != "known" || facts) {
			fresh, at = append(fresh, x), append(at, i)
		}
	}
	if len(fresh) == 0 || len(list) == 0 {
		return found, 0
	}
	pairs, err := r.s.discoveryAI().PictureRepeats(r.e.ctx, r.run, list, fresh)
	if err != nil {
		r.s.Log.Warn("confronto del quadro con le voci già chiuse", "error", err)
		return found, 0
	}
	same := map[int]closedItem{}
	for i, j := range pairs {
		same[at[i]] = r.closed[j]
	}
	return r.settle(found, same)
}

// settle applica le ripetizioni: una voce che aspetta ancora continua con il suo nome e il suo segno, le altre si
// tolgono. Una cosa decisa o con una risposta si riapre solo se poggia su un testo arrivato dopo; una scartata mai.
func (r *pictureRun) settle(found dai.Picture, same map[int]closedItem) (dai.Picture, int) {
	used := map[string]bool{}
	for _, x := range found.Items {
		used[x.Was] = x.Was != ""
	}
	items, repeats := []dai.PictureItem{}, 0
	for i, x := range found.Items {
		c, ok := same[i]
		switch {
		case !ok:
		case c.Waits && c.Kind == x.Kind && !used[c.ID]:
			x.Was, used[c.ID] = c.ID, true
			repeats++
		case c.Waits || c.State == dai.ClosedDropped || !r.reopens(x, c.At):
			repeats++
			continue
		}
		items = append(items, x)
	}
	found.Items = items
	return found, repeats
}

// reopens dice se una voce poggia su materiale arrivato dopo. La nota con le risposte delle persone non conta: cambia a
// ogni risposta e ripete ciò che hanno già detto.
func (r *pictureRun) reopens(x dai.PictureItem, closed time.Time) bool {
	refs := slices.Clone(x.Refs)
	for _, p := range x.Parts {
		refs = append(refs, p.Refs...)
	}
	return slices.ContainsFunc(refs, func(ref dai.PictureRef) bool {
		src := r.refs[ref.Text]
		return src.At.After(closed) && !answersNote(src)
	})
}

func answersNote(src dsc.AssistantSource) bool {
	return src.Kind == "note" && slices.ContainsFunc([]string{i18n.It, i18n.En}, func(lang string) bool {
		before, _, _ := strings.Cut(i18n.T(lang, "discovery.talk.title", i18n.P{"name": "\x00", "day": ""}), "\x00")
		return strings.HasPrefix(src.Title, before)
	})
}
