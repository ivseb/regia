package discovery

import (
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	dai "regia/internal/ai/discovery"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/clip"
)

const (
	// askRunes è quanto testo si legge per una domanda, circa 35 mila token: sta nel costo di pochi centesimi.
	askRunes     = 120000
	notebookPart = 45000
	passageRunes = 9000
)

// askDocs sono i testi numerati di una domanda, con ciò che serve a citarli e a dire che cosa si è letto.
type askDocs struct {
	docs    []dai.Doc
	refs    []dsc.ChatCite
	read    []dsc.ChatRead
	size    int
	skipped int
}

// add numera un testo; heading lo presenta al modello e resta fuori da ciò che si può citare alla lettera.
func (a *askDocs) add(ref dsc.ChatCite, heading, body string) {
	a.docs = append(a.docs, dai.Doc{Label: heading, Body: body})
	ref.Number = len(a.docs)
	a.refs = append(a.refs, ref)
	a.size += len([]rune(body))
}

// addNotebook mette per primo ciò che il gruppo ha già scritto: un testo per ogni cosa da capire.
func (a *askDocs) addNotebook(book dsc.Notebook) {
	for _, t := range book.Topics {
		var b strings.Builder
		b.WriteString("Stato: " + topicState(t.State) + "\n" + t.Known)
		for _, d := range book.Decisions {
			if d.TopicID != t.ID {
				continue
			}
			b.WriteString("\nDa decidere: " + d.Question)
			for i, o := range d.Options {
				b.WriteString("\n- " + o.Text + " (" + o.Who + ")")
				if d.Chosen != nil && *d.Chosen == i {
					b.WriteString(" · scelta")
				}
			}
		}
		for _, n := range book.Needs {
			if n.TopicID == t.ID {
				b.WriteString("\nServe: " + n.Text + " " + n.Note)
			}
		}
		for _, l := range book.Leads {
			if l.TopicID == t.ID {
				b.WriteString("\nPista (" + leadState(l.State) + "): " + l.Title + " " + l.Note)
			}
		}
		if a.size > notebookPart {
			return
		}
		a.add(dsc.ChatCite{Kind: "topic", Ref: t.ID, Label: t.Title}, t.Title, b.String())
	}
}

func topicState(s string) string {
	return map[string]string{"open": "se ne sa poco", "undecided": "da decidere", "clear": "chiaro"}[s]
}

func leadState(s string) string {
	return map[string]string{"todo": "da fare", "waiting": "in attesa", "done": "fatta", "dead": "non ha portato a niente", "unconfirmed": "ipotesi da confermare"}[s]
}

// addSources aggiunge le fonti in ordine di utilità: quella aperta, quelle che parlano della domanda, le più recenti.
// Un testo che non sta intero entra con i passaggi che c'entrano.
func (a *askDocs) addSources(sources []dsc.AssistantSource, page string, terms []string) {
	type ranked struct {
		dsc.AssistantSource
		score int
	}
	list := make([]ranked, len(sources))
	for i, src := range sources {
		list[i] = ranked{src, sourceScore(src, terms)}
		if src.ID == page || src.TopicID == page && page != "" || src.MeetingID == page && page != "" {
			list[i].score += 1000
		}
	}
	slices.SortStableFunc(list, func(x, y ranked) int { return y.score - x.score })
	for _, src := range list {
		body, whole := src.Body, true
		if a.size+len([]rune(body)) > askRunes {
			body, whole = passages(src.Body, terms), false
		}
		if body == "" || a.size+len([]rune(body)) > askRunes {
			a.skipped++
			continue
		}
		label := src.Title
		if src.Area != "" {
			label += " · " + src.Area
		}
		at := src.At
		if src.HeldAt != nil {
			at = *src.HeldAt
		}
		label += " · " + at.Format("2006-01-02")
		a.add(dsc.ChatCite{Kind: "source", SourceID: src.ID, Version: src.Version, Label: src.Title}, label, body)
		a.read = append(a.read, dsc.ChatRead{SourceID: src.ID, Label: src.Title, Whole: whole})
	}
}

func sourceScore(src dsc.AssistantSource, terms []string) int {
	head, body := strings.ToLower(src.Title+" "+src.People+" "+src.Area), strings.ToLower(src.Body)
	score := 0
	for _, term := range terms {
		if strings.Contains(head, term) {
			score += 5
		}
		score += min(strings.Count(body, term), 4)
	}
	return score
}

// passages tiene le righe che parlano della domanda con quella prima e quella dopo.
func passages(body string, terms []string) string {
	lines := strings.Split(body, "\n")
	keep := make([]bool, len(lines))
	for i, line := range lines {
		low := strings.ToLower(line)
		if slices.ContainsFunc(terms, func(t string) bool { return strings.Contains(low, t) }) {
			for j := max(0, i-1); j <= min(len(lines)-1, i+1); j++ {
				keep[j] = true
			}
		}
	}
	var out []string
	size := 0
	for i, line := range lines {
		if !keep[i] {
			continue
		}
		if size += len([]rune(line)); size > passageRunes {
			break
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func (a *askDocs) addCompany(docs []companyDoc) {
	for _, d := range docs {
		if a.size > askRunes {
			return
		}
		a.add(dsc.ChatCite{Kind: d.Kind, Ref: d.Ref, Label: d.Label}, d.Label, clip.Runes(d.Body, 4000))
		a.read = append(a.read, dsc.ChatRead{Label: d.Label, Whole: true})
	}
}

// cited trasforma i numeri usati dalla risposta in riferimenti da aprire.
func (a *askDocs) cited(found []dai.Cite) []dsc.ChatCite {
	out := []dsc.ChatCite{}
	for _, c := range found {
		ref := a.refs[c.Number-1]
		ref.Quote = c.Quote
		out = append(out, ref)
	}
	return out
}

// stillReadable controlla che le fonti citate siano ancora visibili a chi ha chiesto.
func stillReadable(tx pgx.Tx, e *discoveryEnv, id string, cites []dsc.ChatCite) error {
	for _, c := range cites {
		if c.SourceID == "" {
			continue
		}
		if _, err := dsc.SourceForAssistant(e.ctx, tx, id, c.SourceID); err != nil {
			return err
		}
	}
	return nil
}
