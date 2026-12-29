package discovery

import (
	"strconv"
	"strings"
	"testing"

	dai "regia/internal/ai/discovery"
	"regia/internal/modules/architecture"
	dsc "regia/internal/modules/discovery"
)

// Con un catalogo grande passano solo le applicazioni di cui i testi parlano, le più nominate per prime.
func TestDocumentCensusFollowsTheTexts(t *testing.T) {
	census := []architecture.CensusApp{{ID: "sinistri", Name: "Gestore sinistri"}, {ID: "crm", Name: "Clienti", Code: "CRM"}}
	texts := []dsc.AssistantSource{{Title: "Incontro", Body: "Il CRM non c'entra. I sinistri stanno nel Gestore sinistri: Gestore sinistri regge poco."}}
	if got := mentioned(census, texts); len(got) != 2 {
		t.Fatal("un catalogo piccolo va intero")
	}
	for i := range censusMost {
		census = append(census, architecture.CensusApp{ID: strconv.Itoa(i), Name: "Contabilità " + strconv.Itoa(i)})
	}
	got := mentioned(census, texts)
	if len(got) != 2 || got[0].ID != "sinistri" || got[1].ID != "crm" {
		t.Fatal(got)
	}
}

// Una scelta resta scritta con le parole di chi la sosteneva: a chi scrive il documento si dice che è presa. Una persona
// sola che ragiona ad alta voce non è un disaccordo da decidere.
func TestDocumentFactsSayWhatIsSettled(t *testing.T) {
	side := func(text, who string) dsc.PicturePart { return dsc.PicturePart{Text: text, Who: who} }
	chosen := 0
	facts := documentFacts(dsc.Picture{PictureContent: dsc.PictureContent{Items: []dsc.PictureItem{
		{Kind: "conflict", Text: "Sito o app?", Parts: []dsc.PicturePart{side("Il sito si può usare.", "Fabio"), side("Però è lento.", "fabio")}},
		{Kind: "conflict", Text: "Uno o due sistemi?", Parts: []dsc.PicturePart{side("Uno.", "Fabio"), side("Due.", "Marta")}},
		{Kind: "gap", Text: "Chi risponde il sabato?", Answer: "Nessuno, si guarda il lunedì", Mark: "done"},
	}}}, []dsc.Decision{{Question: "Quando?", Chosen: &chosen, Options: []dsc.Option{{Text: "Marta la vuole a marzo.", Who: "Marta"}, {Text: "A giugno."}}}})
	want := []string{
		"[deciso] Quando? → È deciso: Marta la vuole a marzo. È la posizione di Marta, e il gruppo l'ha scelta. Non vale più: A giugno.",
		"[detto da Fabio] Il sito si può usare (Fabio). Però è lento (fabio)",
		"[da decidere] Uno o due sistemi? Uno (Fabio); oppure Due (Marta)",
		"[ha già risposta · Chi risponde il sabato?] Nessuno, si guarda il lunedì",
	}
	if len(facts) != len(want) {
		t.Fatal(facts)
	}
	for i, f := range facts {
		if got := "[" + f.Label + "] " + f.Text; got != want[i] {
			t.Errorf("%q\nvoluto %q", got, want[i])
		}
	}
}

func TestDocumentTextIsSafeAndOrdered(t *testing.T) {
	w := documentWriter{lang: "it", cites: func(...dai.DocumentRefs) []string { return []string{} }}
	c := w.content(dai.Document{Asked: "Un'app", Inside: []string{"Vedere [la pratica](https://altrove.test)"}, Areas: []string{"Sinistri"},
		Decide: []dai.DocumentRow{{Cells: [3]string{"iPhone | Android?", "Marta"}}}, Apps: []dai.DocumentApp{{Name: "Portale", Effect: "change", Note: "Va cambiato."}}})
	body := documentBody("it", dsc.RequestDocument{DocumentContent: c})
	if strings.Contains(body, "](") || !strings.Contains(body, "| iPhone / Android? | Marta |") {
		t.Fatal(body)
	}
	at := func(s string) int { return strings.Index(body, s) }
	if !(at("## In breve") == 0 && at("## Che cosa si chiede") < at("## Applicazioni toccate") && at("## Applicazioni toccate") < at("## Aree coinvolte")) {
		t.Fatal(body)
	}
}
