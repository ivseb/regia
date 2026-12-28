package discovery

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDocumentRecognisesTheCatalogAndDropsWhatIsNotThere(t *testing.T) {
	in := DocumentInput{Goal: "App per i clienti", Facts: []DocumentFact{{Label: "fatto · Foto", Text: "Si mandano per posta"}},
		Removed: []string{"Archivio"}, Census: []CensusApp{{ID: "uno", Name: "Gestore sinistri", Facts: "criticità: alta", Links: []string{"Portale chiama Gestore sinistri"}}},
		Texts: []PictureText{{Title: "Incontro", Body: "il gestionale regge poco\nla voglio a marzo"}}}
	text, lines := documentText(in)
	for _, want := range []string{"P1 [fatto · Foto] Si mandano per posta", "A1 Gestore sinistri: criticità: alta\n  - Portale chiama Gestore sinistri", "non riproporle:\n- Archivio", "1.2: la voglio a marzo"} {
		if !strings.Contains(text, want) {
			t.Errorf("manca %q in:\n%s", want, text)
		}
	}
	var raw documentAnswer
	if err := json.Unmarshal([]byte(`{"asked":"Un'app","inside":["Vedere la pratica"],"summary_refs":["P1","P9","1.1"],
		"apps":[{"app":"A1","name":"il gestionale","effect":"same"},{"app":"A7","name":"App clienti","effect":"nuova"},{"app":"A1","name":"Gestore sinistri","effect":"change"},{"name":" "}],
		"decide":[{"question":"Quando?","refs":["1.2"]},{"question":" "}]}`), &raw); err != nil {
		t.Fatal(err)
	}
	d := raw.document(documentSource{lines: lines, facts: 1}, in.Census)
	if len(d.Apps) != 2 || d.Apps[0].ID != "uno" || d.Apps[0].Name != "Gestore sinistri" || d.Apps[0].Effect != EffectSame || d.Apps[1].ID != "" || d.Apps[1].Effect != EffectUnsure {
		t.Fatalf("%+v", d.Apps)
	}
	if len(d.SummaryRefs.Facts) != 1 || len(d.SummaryRefs.Lines) != 1 || len(d.Decide) != 1 || d.Decide[0].Refs.Lines[0].Quote != "la voglio a marzo" {
		t.Fatalf("%+v %+v", d.SummaryRefs, d.Decide)
	}
}
