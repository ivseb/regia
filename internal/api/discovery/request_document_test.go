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
