package discovery

import (
	"strings"
	"testing"
	"time"
)

func TestUsesCurrentUTCDate(t *testing.T) {
	clock := time.Date(2026, 12, 20, 0, 30, 0, 0, time.FixedZone("UTC+1", 3600))
	for _, day := range []string{"2026-12-19", "2026-12-20"} {
		text := systemText(askRules, "en", clock)
		if !strings.HasPrefix(text, AskMarker) || !strings.Contains(text, day+" (UTC)") || !strings.Contains(text, "inglese") {
			t.Fatalf("missing UTC date %s", day)
		}
		clock = clock.Add(time.Hour)
	}
}

func TestQuoteKeepsSourceWording(t *testing.T) {
	line := "Paola: «Sotto i 5.000 € firma l’ufficio», e basta così."
	for _, tc := range []struct{ quote, want string }{
		{"sotto i 5.000 € firma l'ufficio", "Sotto i 5.000 € firma l’ufficio"},
		{"FIRMA L’UFFICIO e basta", "firma l’ufficio», e basta"},
		{"sotto i 6.000 € firma l'ufficio", ""},
		{"otto i 5.000 € firma", ""},
		{"basta", ""},
	} {
		got, ok := findQuote(line, tc.quote)
		if got != tc.want || ok != (tc.want != "") {
			t.Fatalf("%q: got %q", tc.quote, got)
		}
	}
	// Una parola accentata in fondo alla riga non deve perdere i suoi byte.
	if got, _ := findQuote("si farà più in là", "farà più in là"); got != "farà più in là" {
		t.Fatalf("%q", got)
	}
}

func TestLinesAndParts(t *testing.T) {
	long := strings.Repeat("Questa è una frase di prova. ", 60)
	lines := splitLines("uno\n\n" + long + "\ndue")
	for _, l := range lines {
		if len([]rune(l)) > lineRunes {
			t.Fatal(len(l))
		}
	}
	if strings.Join(strings.Fields(strings.Join(lines, " ")), " ") != "uno "+strings.TrimSpace(long)+" due" {
		t.Fatal("text lost")
	}
	many := make([]string, 300)
	for i := range many {
		many[i] = strings.Repeat("x", 400)
	}
	next := 0
	for _, p := range splitParts(many) {
		if p[0] != next || (p[1]-p[0])*400 > partRunes {
			t.Fatal(p)
		}
		next = p[1]
	}
	if next != len(many) {
		t.Fatal("last lines skipped")
	}
}

func TestFindingsNeedARealQuote(t *testing.T) {
	lines := []string{"[00:12] Paola: ogni mese arrivano 40 richieste", "e le gestiamo a mano"}
	item := func(topic, quote string) readItem {
		return readItem{Topic: topic, NewTopic: "Volumi", Kind: "fact", Text: "Arrivano 40 richieste al mese", Lines: []int{2}, Quote: quote}
	}
	answer := readAnswer{Points: []readItem{item("T1", "arrivano 40 richieste"), item("T9", "e le gestiamo a mano"), item("T1", "arrivano 400 richieste")}}
	got := answer.findings(lines, []Topic{{ID: "one"}}, nil)
	if len(got) != 2 || got[0].TopicID != "one" || got[0].NewTopic != "" || got[0].Moment != "00:12" || got[1].NewTopic != "Volumi" || got[1].Moment != "00:12" {
		t.Fatalf("%+v", got)
	}
	if len(distinctFindings(got)) != 1 {
		t.Fatal("duplicate kept")
	}
}

func TestCitesOnlyKnownTexts(t *testing.T) {
	docs := []Doc{{Body: "La firma serve sempre"}, {Body: "Il fornitore risponde in due giorni"}}
	got := exactCites(Answer{Text: "Sì [1], in due giorni [2].", Cites: []Cite{{1, "la firma serve sempre"}, {3, "la firma serve sempre"}, {1, "parole inventate qui"}}}, docs)
	if len(got) != 2 || got[0].Quote != "La firma serve sempre" || got[1] != (Cite{Number: 2}) {
		t.Fatalf("%+v", got)
	}
}

func TestPointLabelLeavesUnknownAreaOut(t *testing.T) {
	for want, p := range map[string]Point{"fact": {Kind: "fact"}, "fact, Finanza": {Kind: "fact", Area: "Finanza"}} {
		if got := p.label(); got != want {
			t.Fatalf("%q, want %q", got, want)
		}
	}
}

func TestFindingTopic(t *testing.T) {
	topics, proposed := []Topic{{ID: "one", Title: "Tempi e costi"}}, []string{"Rischi"}
	for _, tc := range []struct{ topic, fresh, id, title string }{
		{"T1", "", "one", ""},
		{"T2", "", "", "Rischi"},
		{"T3", "", "", ""},
		{"", "Che cosa deve fare", "", "Che cosa deve fare"},
		{"Che cosa deve fare", "", "", "Che cosa deve fare"},
		{"", "tempi e costi", "one", ""},
	} {
		if id, title := (readItem{Topic: tc.topic, NewTopic: tc.fresh}).about(topics, proposed); id != tc.id || title != tc.title {
			t.Errorf("%+v: %q %q", tc, id, title)
		}
	}
	if head := readHead(ReadInput{Topics: topics, Proposed: proposed}); !strings.Contains(head, "T2: Rischi") {
		t.Error(head)
	}
}
