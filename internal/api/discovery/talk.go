package discovery

import (
	"slices"
	"strconv"
	"strings"

	dai "regia/internal/ai/discovery"
	dsc "regia/internal/modules/discovery"
)

// maxTalkItems è quante voci si possono scegliere per parlarne insieme.
const maxTalkItems = 12

// talkTopic è una voce di cui si può parlare: con il suo identificativo e, per una decisione presa, la scelta di adesso.
type talkTopic struct {
	id, text, was string
}

// talkBook tiene insieme i codici che vede il modello e le voci vere. I codici valgono per una domanda sola: fra una e
// l'altra il quadro può cambiare, quindi in una conversazione si salvano gli identificativi.
type talkBook struct {
	talk   dai.Talk
	topics map[string]talkTopic
	codes  map[string]string
	counts map[string]int
}

func (b *talkBook) add(prefix string, t talkTopic, state string, lines []string) {
	b.counts[prefix]++
	code := prefix + strconv.Itoa(b.counts[prefix])
	b.topics[code], b.codes[t.id] = t, code
	b.talk.Entries = append(b.talk.Entries, dai.TalkEntry{Code: code, Text: t.text, State: state, Lines: lines})
}

// newTalkBook elenca le voci dalla più urgente: ciò che è da decidere, da confermare, da chiedere, poi ciò che si sa e
// ciò che è già deciso. Le voci scartate restano fuori.
func newTalkBook(p dsc.Picture, decisions []dsc.Decision, writer string) *talkBook {
	b := &talkBook{topics: map[string]talkTopic{}, codes: map[string]string{}, counts: map[string]int{}, talk: dai.Talk{Writer: writer}}
	for _, l := range [][2]string{{"Il problema", p.Problem}, {"Si chiede", p.Asked}, {"Che cosa blocca", p.Blocks}} {
		if l[1] != "" {
			b.talk.Top = append(b.talk.Top, l[0]+": "+l[1])
		}
	}
	for _, kind := range []string{"conflict", "insight", "gap", "known"} {
		if kind == "insight" {
			b.addDecisions(decisions, false)
		}
		for _, x := range p.Items {
			if x.Kind == kind && x.Mark != "dropped" && (kind != "conflict" || x.Mark != "done") {
				b.addItem(x)
			}
		}
	}
	b.addDecisions(decisions, true)
	return b
}

func (b *talkBook) addItem(x dsc.PictureItem) {
	lines := []string{}
	if x.Why != "" {
		lines = append(lines, "perché: "+x.Why)
	}
	label, prefix, state := "", "", ""
	switch x.Kind {
	case "conflict":
		prefix, state = "D", "da decidere, aperta"
	case "insight":
		prefix, state, label = "C", "da confermare, aperta", "indizio: "
		if x.Mark == "kept" || x.Mark == "done" {
			state = "già confermata"
		}
	case "gap":
		prefix, state = "Q", "da chiedere, aperta"
		if x.Answer != "" {
			state = "ha già avuto risposta"
			lines = append(lines, "risposta: "+x.Answer)
		}
	default:
		prefix, state = "F", "si sa"
	}
	if x.Mark == "asked" {
		state = "chiesta a " + x.Who + ", si aspetta la risposta"
	} else if x.Who != "" && x.Kind != "known" {
		lines = append(lines, "può saperlo: "+x.Who)
	}
	for _, p := range x.Parts {
		who := ""
		if p.Who != "" {
			who = p.Who + ": "
		}
		lines = append(lines, label+who+p.Text)
	}
	b.add(prefix, talkTopic{id: x.ID, text: x.Text}, state, lines)
}

func (b *talkBook) addDecisions(decisions []dsc.Decision, taken bool) {
	for _, d := range decisions {
		if (d.Chosen != nil) != taken {
			continue
		}
		if taken {
			choice := d.Options[*d.Chosen].Text
			b.add("S", talkTopic{id: d.ID, text: d.Question, was: choice}, "già deciso", []string{"scelta: " + choice})
			continue
		}
		lines := make([]string, len(d.Options))
		for i, o := range d.Options {
			lines[i] = strings.TrimPrefix(o.Who+": "+o.Text, ": ")
		}
		b.add("D", talkTopic{id: d.ID, text: d.Question}, "da decidere, aperta", lines)
	}
}

// codesOf traduce gli identificativi che arrivano dalla pagina; quelli che non ci sono più si saltano.
func (b *talkBook) codesOf(ids []string) []string {
	out := []string{}
	for _, id := range ids[:min(len(ids), maxTalkItems)] {
		if code := b.codes[id]; code != "" && !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return out
}

// draftOf riprende la bozza rimasta in sospeso nell'ultima risposta.
func (b *talkBook) draftOf(past []dsc.Exchange) (out []dai.TalkChange) {
	if len(past) == 0 || past[len(past)-1].Answer.Closed {
		return nil
	}
	for _, c := range past[len(past)-1].Answer.Draft {
		if c.On != "" && b.codes[c.On] == "" {
			continue
		}
		title := ""
		if c.On == "" {
			title = c.Title
		}
		out = append(out, dai.TalkChange{Do: c.Do, On: b.codes[c.On], Title: title, Text: c.Text, Who: c.Who})
	}
	return out
}

// result riporta ciò che ha detto il modello sulle voci vere.
func (b *talkBook) result(found dai.Answer, answer *dsc.ChatAnswer) {
	answer.Reply = b.talk.Reply
	for _, code := range found.About {
		t := b.topics[code]
		answer.About = append(answer.About, dsc.ChatTopic{ID: t.id, Text: t.text})
	}
	for _, c := range found.Draft {
		change := dsc.Change{Do: c.Do, Title: c.Title, Text: c.Text, Who: c.Who}
		if t, ok := b.topics[c.On]; ok {
			change.On, change.Title, change.Was = t.id, t.text, t.was
		}
		answer.Draft = append(answer.Draft, change)
	}
}

// saidBefore è una risposta come la rilegge il modello: con ciò che la persona ha confermato, che adesso vale.
func saidBefore(x dsc.Exchange) string {
	if !x.Answer.Closed {
		return x.Answer.Text
	}
	if len(x.Answer.Saved) == 0 {
		return x.Answer.Text + "\n(La bozza è stata lasciata perdere.)"
	}
	saved := make([]string, len(x.Answer.Saved))
	for i, c := range x.Answer.Saved {
		saved[i] = strings.TrimSpace(c.Title + " " + c.Text)
	}
	return x.Answer.Text + "\n(Confermato e già salvato: " + strings.Join(saved, "; ") + ")"
}
