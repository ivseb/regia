//go:build devtools

package fakeai

import (
	"regexp"
	"strings"
)

var (
	documentFact = regexp.MustCompile(`(?m)^(P\d+) \[([^\]]+)\] (.+)$`)
	documentApp  = regexp.MustCompile(`(?m)^(A\d+) ([^:]+): `)
)

// documentLine è una voce qualsiasi della risposta: ogni elenco ne usa solo alcune colonne.
type documentLine struct {
	App      string   `json:"app,omitempty"`
	Name     string   `json:"name,omitempty"`
	Effect   string   `json:"effect,omitempty"`
	Note     string   `json:"note,omitempty"`
	Said     string   `json:"said,omitempty"`
	Text     string   `json:"text,omitempty"`
	Question string   `json:"question,omitempty"`
	Who      string   `json:"who,omitempty"`
	Topic    string   `json:"topic,omitempty"`
	Known    string   `json:"known,omitempty"`
	Missing  string   `json:"missing,omitempty"`
	Measure  string   `json:"measure,omitempty"`
	Today    string   `json:"today,omitempty"`
	Target   string   `json:"target,omitempty"`
	Refs     []string `json:"refs"`
}

type documentReply struct {
	Why         string         `json:"why"`
	Asked       string         `json:"asked"`
	SummaryRefs []string       `json:"summary_refs"`
	Inside      []string       `json:"inside"`
	Outside     []string       `json:"outside"`
	ScopeRefs   []string       `json:"scope_refs"`
	Apps        []documentLine `json:"apps"`
	Areas       []string       `json:"areas"`
	Settled     []documentLine `json:"settled"`
	Times       []documentLine `json:"times"`
	Decide      []documentLine `json:"decide"`
	Later       []string       `json:"later"`
	Goals       []documentLine `json:"goals"`
}

// discoveryDocument scrive un documento dal quadro: i fatti diventano ciò che si chiede, le cose da decidere e quelle che
// mancano vanno al loro posto. Un'applicazione del catalogo nominata nei testi va cambiata; l'app dei clienti è nuova.
func discoveryDocument(text string) Step {
	first := []string{"P1"}
	out := documentReply{
		Why: "Si lavora ancora a mano.", Asked: "Un’app per seguire le pratiche.", SummaryRefs: first,
		Inside: []string{}, Outside: []string{"La vendita di polizze"}, ScopeRefs: first, Areas: []string{"Assistenza clienti"},
		Settled: []documentLine{}, Decide: []documentLine{}, Later: []string{},
		Times: []documentLine{{Topic: "Quando", Known: "Entro l’estate", Missing: "Una data", Refs: first}},
		Goals: []documentLine{{Measure: "Pratiche ferme in un mese", Today: "40", Target: "20", Refs: first}},
	}
	for _, m := range documentFact.FindAllStringSubmatch(text, -1) {
		switch label := m[2]; {
		case strings.HasPrefix(label, "fatto"):
			out.Inside = append(out.Inside, m[3])
		case label == "deciso":
			out.Settled = append(out.Settled, documentLine{Text: m[3], Who: "Il gruppo", Refs: []string{m[1]}})
		case label == "da decidere":
			out.Decide = append(out.Decide, documentLine{Question: m[3], Who: "La direzione", Refs: []string{m[1]}})
		// Come fa a volte un modello piccolo, rimette fra le domande anche una che ha già risposta.
		case strings.HasPrefix(label, "ha già risposta · "):
			out.Later = append(out.Later, strings.TrimPrefix(label, "ha già risposta · "))
		case label == "non si sa":
			out.Later = append(out.Later, m[3])
		}
	}
	_, texts, _ := strings.Cut(text, "\n1.1: ")
	texts = strings.ToLower(texts)
	line := []string{"1.1"}
	for _, m := range documentApp.FindAllStringSubmatch(text, -1) {
		if strings.Contains(texts, strings.ToLower(m[2])) {
			out.Apps = append(out.Apps, documentLine{App: m[1], Name: m[2], Effect: "change", Note: "Deve rispondere anche all’app.", Said: "Oggi si usa solo dagli uffici.", Refs: line})
		}
	}
	out.Apps = append(out.Apps, documentLine{Name: "App per i clienti", Effect: "new", Note: "È la prima app dell’azienda.", Refs: line})
	return jsonStep(out)
}
