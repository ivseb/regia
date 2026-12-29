//go:build devtools

package fakeai

import (
	"regexp"
	"strings"

	dai "regia/internal/ai/discovery"
)

var (
	talkReply = regexp.MustCompile(`Sta rispondendo a ([DCQFS]\d+)\.`)
	talkFocus = regexp.MustCompile(`Ha scelto di parlare di: ([DCQFS]\d+)`)
	talkEntry = regexp.MustCompile(`(?m)^([DCQFS]\d+) \[([^\]]*)\] (.*)$`)
	talkAsk   = regexp.MustCompile(`(?i)chiediamo a (\p{Lu}\p{L}+)`)
)

// discoveryTalk ragiona su una voce: «è deciso» o una risposta diventano una bozza, «chiediamo a Nome» una domanda, «parliamo
// di» una voce da discutere. ok è falso se la persona sta solo facendo una domanda sul materiale.
func discoveryTalk(text string) (step Step, ok bool) {
	at := strings.LastIndex(text, "\nDomanda: ")
	said, before := strings.TrimSpace(text[at+len("\nDomanda: "):]), text[:at]
	if !strings.Contains(before, "\nLe voci:\n") {
		return Step{}, false
	}
	low := strings.ToLower(said)
	code := ""
	if m := talkReply.FindStringSubmatch(before); m != nil {
		code = m[1]
	} else if m := talkFocus.FindStringSubmatch(before); m != nil {
		code = m[1]
	}
	reply := talkReply.MatchString(before)
	if code == "" {
		for _, m := range talkEntry.FindAllStringSubmatch(before, -1) {
			if strings.Contains(m[2], "aperta") {
				code = m[1]
				break
			}
		}
	}
	if code == "" {
		return Step{}, false
	}
	settled := reply || strings.Contains(low, "è deciso")
	if !settled && !strings.Contains(low, "parliamo") {
		return Step{}, false
	}
	out := dai.Answer{Found: true, About: []string{code}, Draft: []dai.TalkChange{}, Next: []string{"Sì, è deciso"}}
	if !settled {
		out.Text = "Il punto da cui partirei è questo. Che cosa avete in mente?"
		return jsonStep(out), true
	}
	if !reply {
		out.Text = "Bene. Resta da capire quanto costa."
	}
	do := map[string]string{"D": "decide", "S": "decide", "Q": "answer", "C": "confirm", "F": "correct"}[code[:1]]
	out.Draft = append(out.Draft, dai.TalkChange{Do: do, On: code, Text: strings.ToUpper(said[:1]) + said[1:]})
	if m := talkAsk.FindStringSubmatch(said); m != nil {
		out.Draft = append(out.Draft, dai.TalkChange{Do: "ask", Text: "Quanto costa?", Who: m[1]})
	}
	return jsonStep(out), true
}
