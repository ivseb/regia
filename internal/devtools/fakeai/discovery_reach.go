//go:build devtools

package fakeai

import (
	"encoding/json"
	"regexp"
	"strings"

	"regia/internal/ai"
	dai "regia/internal/ai/discovery"
)

type (
	reachReply struct {
		Verdict  string         `json:"verdict"`
		Note     string         `json:"note"`
		Answer   string         `json:"answer"`
		Evidence []proof        `json:"evidence"`
		Links    []dai.SeenLink `json:"links"`
	}
	reachSumReply struct {
		Summary string   `json:"summary"`
		Decide  []string `json:"decide"`
	}
)

var alsoTalksTo = regexp.MustCompile(`parla con ([\w ]+)`)

// discoveryReach guarda un'applicazione: cerca la parola più lunga del cambiamento e, se la trova, dice che va
// cambiata. Una riga che dice «parla con …» è un collegamento da segnalare.
func discoveryReach(text string, last ai.Message) Step {
	if len(last.ToolResults) == 0 {
		return callStep("search", "pattern", longestWord(text[strings.LastIndex(text, "Cambiamento: ")+len("Cambiamento: "):]))
	}
	found := last.ToolResults[0].Content
	m := codeHit.FindStringSubmatch(found)
	if m == nil {
		return jsonStep(reachReply{Verdict: "same", Note: "Non usa questo dato.", Answer: "Oggi non lo riceve e non lo mostra."})
	}
	out := reachReply{Verdict: "change", Note: "Conosce solo i valori di oggi.", Answer: "Un valore nuovo viene scartato senza avvisare nessuno.",
		Evidence: []proof{{File: m[1], Line: json.Number(m[2]), Shows: "I valori ammessi"}}}
	if also := alsoTalksTo.FindStringSubmatch(found); also != nil {
		out.Links = []dai.SeenLink{{With: also[1], How: "Gli manda lo stato a ogni cambio."}}
	}
	return jsonStep(out)
}

func discoveryReachSum(text string) Step {
	n := strings.Count(text, ": da cambiare")
	if n == 0 {
		return jsonStep(reachSumReply{Summary: "Nessuna applicazione da cambiare."})
	}
	return jsonStep(reachSumReply{Summary: "Il dato nasce nella prima applicazione e arriva fino ai clienti.", Decide: []string{"Il cliente riceve un avviso?"}})
}

func longestWord(text string) (word string) {
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" ?.,;:!'’«»", r) }) {
		if len(w) > len(word) {
			word = w
		}
	}
	return word
}
