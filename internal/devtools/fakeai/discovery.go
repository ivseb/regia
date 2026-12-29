//go:build devtools

package fakeai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"regia/internal/ai"
	dai "regia/internal/ai/discovery"
)

var (
	numberedLine = regexp.MustCompile(`(?m)^(\d+): (.+)$`)
	topicLine    = regexp.MustCompile(`(?m)^T(\d+): (.+)$`)
	tidyLine     = regexp.MustCompile(`(?m)^([KP]\d+)(?: \[[a-z]+(?:, ([^\]]*))?\])?:? (.+)$`)
	codeHit      = regexp.MustCompile(`(?m)^(\S+?):(\d+): `)
	pictureLine  = regexp.MustCompile(`(?m)^(\d+\.\d+): (.+)$`)
	pictureOld   = regexp.MustCompile(`(?m)^(Q\d+) \[([a-z]+)\] (.+)$`)
	pictureShut  = regexp.MustCompile(`(?m)^N\d+ \[([a-z]+)\] `)
	askDocLine   = regexp.MustCompile(`(?m)^\[(\d+)\] (.+)$`)
)

// Le risposte del modello simulato, con i campi che la Discovery si aspetta.
type (
	questionsReply struct {
		Questions []dai.Question `json:"questions"`
	}
	proof struct {
		File  string      `json:"file"`
		Line  json.Number `json:"line"`
		Shows string      `json:"shows"`
	}
	codeReply struct {
		Outcome  string   `json:"outcome"`
		Answer   string   `json:"answer"`
		Evidence []proof  `json:"evidence"`
		Unsure   []string `json:"unsure"`
	}
	finding struct {
		Topic    string `json:"topic"`
		NewTopic string `json:"new_topic"`
		Kind     string `json:"kind"`
		Text     string `json:"text"`
		Title    string `json:"title"`
		Why      string `json:"why"`
		Lines    []int  `json:"lines"`
		Quote    string `json:"quote"`
	}
	readReply struct {
		Points []finding `json:"points"`
		Leads  []finding `json:"leads"`
		Open   []finding `json:"open"`
	}
	row struct {
		Text string   `json:"text"`
		Who  string   `json:"who,omitempty"`
		Refs []string `json:"refs"`
	}
	conflict struct {
		Question string `json:"question"`
		Sides    []row  `json:"sides"`
	}
	tidyReply struct {
		Known     []row      `json:"known"`
		Conflicts []conflict `json:"conflicts"`
		Missing   []string   `json:"missing"`
	}
	pictureRow struct {
		Was      string   `json:"was"`
		Area     string   `json:"area"`
		Text     string   `json:"text,omitempty"`
		Question string   `json:"question,omitempty"`
		Why      string   `json:"why,omitempty"`
		WrongIf  string   `json:"wrong_if,omitempty"`
		Ask      string   `json:"ask,omitempty"`
		Who      string   `json:"who,omitempty"`
		Refs     []string `json:"refs,omitempty"`
		Sides    []row    `json:"sides,omitempty"`
		Clues    []row    `json:"clues,omitempty"`
	}
	pictureReply struct {
		Problem   string       `json:"problem"`
		Asked     string       `json:"asked"`
		Blocks    string       `json:"blocks"`
		Changes   []string     `json:"changes"`
		Known     []pictureRow `json:"known"`
		Conflicts []pictureRow `json:"conflicts"`
		Insights  []pictureRow `json:"insights"`
		Gaps      []pictureRow `json:"gaps"`
	}
)

// discoveryRules risponde alle richieste della Discovery; ok è falso se la richiesta non è una di queste.
func discoveryRules(req ai.Request) (step Step, ok bool) {
	text := req.Messages[0].Text
	switch {
	case strings.HasPrefix(req.System, dai.ReadMarker):
		return discoveryRead(text), true
	case strings.HasPrefix(req.System, dai.PictureMarker):
		return discoveryPicture(text), true
	case strings.HasPrefix(req.System, dai.RepeatsMarker):
		return discoveryRepeats(text), true
	case strings.HasPrefix(req.System, dai.DocumentMarker):
		return discoveryDocument(text), true
	case strings.HasPrefix(req.System, dai.TidyMarker):
		return discoveryTidy(text), true
	case strings.HasPrefix(req.System, dai.PrepareMarker):
		return jsonStep(questionsReply{[]dai.Question{
			{Text: "Quante volte è successo nell’ultimo mese?", Why: "Dà un numero a quello che oggi è un’impressione."},
			{Text: "Chi decide quando il caso è fuori dal normale?", Why: "Oggi non risulta scritto da nessuna parte."},
		}}), true
	case strings.HasPrefix(req.System, dai.NamingMarker):
		return discoveryName(text), true
	case strings.HasPrefix(req.System, dai.AskMarker):
		return discoveryAsk(text), true
	}
	if strings.HasPrefix(req.System, dai.ReachSumMarker) {
		return discoveryReachSum(text), true
	}
	if strings.HasPrefix(req.System, dai.ReachMarker) {
		return discoveryReach(text, req.Messages[len(req.Messages)-1]), true
	}
	if strings.HasPrefix(req.System, dai.CodeMarker) {
		return discoveryCode(text, req.Messages[len(req.Messages)-1]), true
	}
	return Step{}, false
}

// discoveryName dà un nome riconoscibile: le ultime tre parole del racconto, o il problema preso dal primo testo.
func discoveryName(text string) Step {
	reply := struct {
		Title string `json:"title"`
		Goal  string `json:"goal"`
	}{}
	if story, ok := strings.CutPrefix(text, "Racconto:\n"); ok {
		words := strings.Fields(strings.TrimRight(story, ". \n"))
		reply.Title = "Nome: " + strings.Join(words[max(0, len(words)-3):], " ")
	} else {
		lines := strings.Split(strings.TrimSpace(text), "\n")
		reply.Title, reply.Goal = "Nome dai file", "Dai file: "+lines[len(lines)-1]
	}
	return jsonStep(reply)
}

// discoveryCode cerca la parola più lunga della domanda e risponde con la prima riga trovata.
func discoveryCode(text string, last ai.Message) Step {
	question := text[strings.LastIndex(text, "Domanda: ")+len("Domanda: "):]
	if len(last.ToolResults) == 0 {
		return callStep("search", "pattern", longestWord(question))
	}
	m := codeHit.FindStringSubmatch(last.ToolResults[0].Content)
	if m == nil {
		return jsonStep(codeReply{Outcome: "no", Answer: "Oggi il prodotto non lo fa."})
	}
	return jsonStep(codeReply{Outcome: "partial", Answer: "Il prodotto lo fa già in parte: manca la regola per i casi urgenti.",
		Evidence: []proof{{File: m[1], Line: json.Number(m[2]), Shows: "La regola di oggi"}}, Unsure: []string{"Se vale anche per i fornitori."}})
}

// callStep chiama uno strumento con un solo argomento.
func callStep(tool, name, value string) Step {
	return Step{Calls: []Call{{Name: tool, Input: map[string]any{name: value}}}}
}

// discoverySummary riporta la prima riga del quadro, o dice che non c'è.
func discoverySummary(content string) string {
	title, brief := "", "il quadro non c’è ancora."
	for _, line := range strings.Split(content, "\n") {
		if t, ok := strings.CutPrefix(line, "titolo: "); ok {
			title = t
		}
		if t, ok := strings.CutPrefix(line, "Che cosa blocca: "); ok {
			brief = t
		}
	}
	return "Nella Discovery «" + title + "»: " + brief
}

func hasTool(req ai.Request, name string) bool {
	return slices.ContainsFunc(req.Tools, func(t ai.ToolSpec) bool { return t.Name == name })
}

func jsonStep(v any) Step {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return Step{Text: string(b)}
}

// discoveryRead ricava una proposta da ogni riga: domanda, pista («chiedi a», «senti»), idea («vorrei»), impressione
// («secondo me») o fatto. Il primo argomento le raccoglie tutte.
func discoveryRead(text string) Step {
	head, body, _ := strings.Cut(text, "\nFonte «")
	topic, fresh := "", "Che cosa succede oggi"
	if m := topicLine.FindStringSubmatch(head); m != nil {
		topic, fresh = "T"+m[1], ""
	}
	var points, leads, open []finding
	for _, m := range numberedLine.FindAllStringSubmatch(body, -1) {
		words := strings.Fields(m[2])
		if len(words) < 4 || strings.Contains(head, m[2]) {
			continue
		}
		line, low := 0, strings.ToLower(m[2])
		_, _ = fmt.Sscan(m[1], &line)
		it := finding{Topic: topic, NewTopic: fresh, Text: m[2], Lines: []int{line}, Quote: strings.Join(words[:min(len(words), 14)], " ")}
		switch {
		case strings.HasSuffix(low, "?"):
			open = append(open, it)
		case strings.Contains(low, "chiedi a ") || strings.Contains(low, "senti "):
			it.Kind, it.Title, it.Why = "person", m[2], "Può confermare come funziona oggi."
			leads = append(leads, it)
		case strings.Contains(low, "vorrei"):
			it.Kind = "idea"
			points = append(points, it)
		case strings.Contains(low, "secondo me"):
			it.Kind = "opinion"
			points = append(points, it)
		default:
			it.Kind = "fact"
			points = append(points, it)
		}
	}
	return jsonStep(readReply{Points: points, Leads: leads, Open: open})
}

// discoveryPicture mette insieme tutte le righe: «Secondo X: …» sono posizioni diverse sulla stessa scelta, una domanda
// è una cosa che manca, il resto sono fatti. Con due fatti c'è anche una deduzione. Una voce di prima dello stesso tipo continua,
// e ciò che è già chiuso non si ripropone.
func discoveryPicture(text string) Step {
	old := map[string][]string{}
	for _, m := range pictureOld.FindAllStringSubmatch(text, -1) {
		old[m[2]] = append(old[m[2]], m[1])
	}
	was := func(kind string) string {
		if len(old[kind]) == 0 {
			return ""
		}
		code := old[kind][0]
		old[kind] = old[kind][1:]
		return code
	}
	shut := map[string]bool{}
	for _, m := range pictureShut.FindAllStringSubmatch(text, -1) {
		shut[m[1]] = true
	}
	reply := pictureReply{Problem: "Si lavora ancora a mano.", Asked: "Un’app per seguire le pratiche.", Blocks: "Non c’è accordo su quando partire.",
		Changes: []string{"È arrivato materiale nuovo."}}
	var sides, clues []row
	for _, m := range pictureLine.FindAllStringSubmatch(text, -1) {
		refs := []string{m[1]}
		who, said, two := strings.Cut(strings.TrimPrefix(m[2], "Secondo "), ": ")
		switch {
		case strings.HasPrefix(m[2], "Secondo ") && two:
			sides = append(sides, row{Text: said, Who: who, Refs: refs})
		case strings.HasSuffix(m[2], "?"):
			reply.Gaps = append(reply.Gaps, pictureRow{Was: was("manca"), Area: "Che cosa resta da chiarire", Text: m[2], Who: "Chi segue il processo", Refs: refs})
		default:
			reply.Known = append(reply.Known, pictureRow{Was: was("fatto"), Area: "Come funziona oggi", Text: m[2], Refs: refs})
			clues = append(clues, row{Text: m[2], Refs: refs})
		}
	}
	if len(sides) > 1 && !shut["disaccordo"] {
		reply.Conflicts = []pictureRow{{Was: was("disaccordo"), Area: "Tempi e costi", Question: "Quando si parte?", Sides: sides}}
	}
	if len(clues) > 1 && !shut["deduzione"] {
		code, said, seen := was("deduzione"), "Serve un passaggio in più che oggi nessuno ha nominato.", clues[:2]
		// Una deduzione che continua, con materiale nuovo, si precisa e poggia anche sull'ultima cosa arrivata.
		if strings.HasPrefix(code, "Q") && len(clues) > 2 {
			said, seen = "Serve un passaggio in più, che regga anche ciò che è arrivato dopo.", []row{clues[0], clues[len(clues)-1]}
		}
		reply.Insights = []pictureRow{{Was: code, Area: "Come funziona oggi", Text: said, Why: "Il lavoro è più grande di come è descritto.",
			Clues: seen, WrongIf: "Se quel passaggio c’è già.", Ask: "Esiste già un passaggio che fa questo?", Who: "I tecnici"}}
	}
	return jsonStep(reply)
}

// discoveryTidy riscrive ogni riga e mette a confronto i primi due punti che vengono da aree diverse.
func discoveryTidy(text string) Step {
	known, sides := []row{}, []row{}
	for _, m := range tidyLine.FindAllStringSubmatch(text, -1) {
		r := row{Text: strings.TrimSuffix(m[3], ".") + ".", Refs: []string{m[1]}}
		known = append(known, r)
		if m[2] != "" && len(sides) < 2 && (len(sides) == 0 || sides[0].Who != m[2]) {
			r.Who = m[2]
			sides = append(sides, r)
		}
	}
	var conflicts []conflict
	if len(sides) == 2 {
		conflicts = append(conflicts, conflict{Question: "Quale delle due strade vale?", Sides: sides})
	}
	return jsonStep(tidyReply{Known: known, Conflicts: conflicts, Missing: []string{"Il numero dei casi in un mese."}})
}

// discoveryAsk risponde con il primo testo che contiene una parola lunga della domanda.
func discoveryAsk(text string) Step {
	if step, ok := discoveryTalk(text); ok {
		if strings.Contains(text[strings.LastIndex(text, "\nDomanda: "):], "con calma") {
			step.Wait = 5 * time.Second
		}
		if strings.HasSuffix(strings.TrimSpace(text), "rispondi male") {
			return Step{Text: "non è una risposta"}
		}
		return step
	}
	if at := strings.Index(text, "\nChi scrive: "); at >= 0 {
		text = text[:at] + text[strings.LastIndex(text, "\nDomanda: "):]
	}
	i := strings.LastIndex(text, "\nDomanda: ")
	question, docs := strings.ToLower(text[i+len("\nDomanda: "):]), text[:i]
	heads := askDocLine.FindAllStringSubmatchIndex(docs, -1)
	for n, h := range heads {
		end := len(docs)
		if n+1 < len(heads) {
			end = heads[n+1][0]
		}
		number, body := 0, docs[h[1]:end]
		_, _ = fmt.Sscan(docs[h[2]:h[3]], &number)
		for _, line := range strings.Split(body, "\n") {
			for _, word := range strings.FieldsFunc(question, func(r rune) bool { return strings.ContainsRune(" ?.,;:!'’«»", r) }) {
				if len([]rune(word)) < 5 || !strings.Contains(strings.ToLower(line), word) || len(strings.Fields(line)) < 3 {
					continue
				}
				quote := strings.Fields(line)
				return jsonStep(dai.Answer{Text: fmt.Sprintf("Nel materiale si legge: %s [%d]", strings.TrimSpace(line), number), Found: true,
					Cites: []dai.Cite{{Number: number, Quote: strings.Join(quote[:min(len(quote), 14)], " ")}}, Next: []string{"Che cosa manca ancora?"}})
			}
		}
	}
	return jsonStep(dai.Answer{Text: "Nel materiale non c’è. Potrebbe saperlo chi segue il processo."})
}
