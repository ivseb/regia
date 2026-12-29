package discovery

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	dai "regia/internal/ai/discovery"
	"regia/internal/engine"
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

// Una scelta resta scritta con le parole di chi la sosteneva: a chi scrive il documento si dice che è presa.
func TestDocumentFactsSayWhatIsSettled(t *testing.T) {
	side := func(text, who string) dsc.PicturePart { return dsc.PicturePart{Text: text, Who: who} }
	chosen := 0
	facts := documentFacts(dsc.Picture{PictureContent: dsc.PictureContent{Items: []dsc.PictureItem{
		{Kind: "conflict", Text: "Uno o due sistemi?", Parts: []dsc.PicturePart{side("Uno.", "Fabio"), side("Due.", "Marta")}},
		{Kind: "gap", Text: "Chi risponde il sabato?", Answer: "Nessuno, si guarda il lunedì", Mark: "done"},
	}}}, []dsc.Decision{{Question: "Quando?", Chosen: &chosen, Options: []dsc.Option{{Text: "Marta la vuole a marzo.", Who: "Marta"}, {Text: "A giugno."}}}})
	want := []string{
		"[deciso] Quando? → È deciso: Marta la vuole a marzo. È la posizione di Marta, e il gruppo l'ha scelta. Non vale più: A giugno.",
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
	doc := dsc.RequestDocument{DocumentContent: c}
	// Nessun campo raccoglie i pezzi: il documento resta intero nella descrizione, tranne le cose da decidere.
	got := splitDocument("it", doc, nil)
	at := func(s string) int { return strings.Index(got.body, s) }
	if strings.Contains(got.body, "](") || !(at("## In breve") == 0 && at("## Che cosa si chiede") < at("## Applicazioni toccate") && at("## Applicazioni toccate") < at("## Aree coinvolte")) {
		t.Fatal(got.body)
	}
	if want := []dsc.ProposalQuestion{{Question: "iPhone / Android?", Who: "Marta"}}; !slices.Equal(got.questions, want) || strings.Contains(got.body, "Android") {
		t.Fatal(got.questions, got.body)
	}
}

// Ogni pezzo va nel campo che lo raccoglie, il perché apre la descrizione e niente si perde.
func TestDocumentPiecesFindTheirField(t *testing.T) {
	collects := func(key string, pieces ...string) engine.FieldView {
		return engine.FieldView{Key: key, Settings: engine.FieldSettings{FromDiscovery: pieces}}
	}
	fields := []engine.FieldView{collects("obiettivi", "asked"), collects("requisiti", "inside"), collects("vincoli", "outside", "areas")}
	doc := dsc.RequestDocument{DocumentContent: dsc.DocumentContent{Parts: []dsc.DocumentPart{
		{Key: dsc.PartSummary, Text: "**Perché.** Si perde tempo.\n\n**Che cosa si chiede.** Un'app."},
		{Key: dsc.PartScope, Text: "**Dentro**\n\n- foto\n\n**Fuori, per ora**\n\n- pagamenti"},
		{Key: "areas", Text: "- Sinistri"},
		{Key: "goals", Text: "Meno telefonate."},
		{Key: dsc.PartDecide, Text: "Chi paga?\n- Quando si parte?"},
	}}}
	got := splitDocument("it", doc, fields)
	if want := "Si perde tempo."; !strings.HasPrefix(got.body, want) || !strings.Contains(got.body, "Meno telefonate.") {
		t.Errorf("descrizione: %q", got.body)
	}
	if got.fields["obiettivi"] != "Un'app." || got.fields["requisiti"] != "- foto" {
		t.Errorf("campi: %q", got.fields)
	}
	if v := got.fields["vincoli"]; !strings.Contains(v, "- pagamenti") || !strings.Contains(v, "- Sinistri") || !strings.Contains(v, "**") {
		t.Errorf("due pezzi nello stesso campo hanno il loro nome: %q", v)
	}
	if want := []dsc.ProposalQuestion{{Question: "Chi paga?"}, {Question: "Quando si parte?"}}; !slices.Equal(got.questions, want) {
		t.Errorf("domande: %v", got.questions)
	}
}
