package interview

import (
	"slices"
	"strings"
	"testing"

	"regia/internal/ai"
)

func parsed(t *testing.T, raw string) answer {
	t.Helper()
	var a answer
	if err := ai.ParseObject(raw, &a); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestClean(t *testing.T) {
	in := Input{Turns: []Turn{{Said: "a", About: "boundary"}, {Unknown: true}}, Edited: []string{"goal"},
		Form: []Question{{Key: "form.area", Kind: "enum", Options: []string{"Sinistri", "Polizze"}}, {Key: "form.when", Kind: "date"}, {Key: "form.calls", Kind: "integer"}}}
	raw := parsed(t, `{"reply":" Capito. ","question":"Quante?","about":"weight","by":"presto",
		"fields":{"title":"`+strings.Repeat("t", 200)+`","goal":"riscritto","weight":30,"boundary":"Da chiarire: quale data.","scope":"Da chiarire.","inventato":"x","people":["a"]},
		"form":{"form.area":"sinistri","form.when":"domani","form.calls":30,"form.altro":"x"},
		"choices":["Poche","Poche","Tante",12,"Quarta"],"ask":{"who":"Chi risponde al telefono","message":"Quante sono?"}}`)
	out := raw.clean(in)
	if out.Reply != "Capito." || len([]rune(out.Fields["title"])) != 180 || out.Fields["weight"] != "30" || out.Fields["boundary"] == "" || len(out.Fields) != 3 {
		t.Fatalf("campi: %+v", out)
	}
	if out.Form["form.area"] != "Sinistri" || out.Form["form.calls"] != "30" || len(out.Form) != 2 || out.By != "" {
		t.Fatalf("modulo: %+v", out)
	}
	if len(out.Choices) != 3 || out.Choices[2] != "12" || out.About != "weight" || out.Ask.Message == "" {
		t.Fatalf("domanda: %+v", out)
	}
	in.Last = true
	if out := raw.clean(in); out.Question != "" || out.About != "" || out.Choices != nil || out.Ask.Who == "" {
		t.Fatalf("ultima: %+v", out)
	}
	in = Input{Turns: []Turn{{Said: "a"}}}
	raw.About, raw.By = "budget", "2027-03-31"
	if out := raw.clean(in); out.About != "" || out.By != "2027-03-31" || out.Ask.Who != "" {
		t.Fatalf("senza modulo: %+v", out)
	}
}

func TestFit(t *testing.T) {
	long := strings.Repeat("à", 50000)
	in := Input{Turns: []Turn{{FileText: long}, {FileText: long}, {FileText: "breve"}}}
	out := in.fit()
	if out.Turns[0].FileText == long || out.Turns[1].FileText != long || out.Turns[2].FileText != "breve" || in.Turns[0].FileText != long {
		t.Fatal("resta il testo dei file più recenti, senza toccare il racconto")
	}
}

// Un modello piccolo scrive "" dove non ha niente da dire, anche al posto di un oggetto: la risposta resta buona.
func TestCleanAcceptsEmptyStrings(t *testing.T) {
	raw := parsed(t, `{"reply":"Capito.","fields":{"title":"Avvisi","scope":""},"form":"","by":null,"question":"Quante?","about":"weight","choices":"","ask":""}`)
	if out := raw.clean(Input{Turns: []Turn{{Said: "a"}}}); out.Question != "Quante?" || out.Fields["title"] != "Avvisi" || len(out.Fields) != 1 {
		t.Fatalf("risposta: %+v", out)
	}
}

func TestFormQuestion(t *testing.T) {
	in := Input{Turns: []Turn{{Said: "a"}}, Filled: map[string]string{"goal": "x", "weight": "Da chiarire"}, Edited: []string{"people"},
		Form: []Question{{Key: "form.area", Kind: "enum", Options: []string{"Sinistri", "Polizze"}, Required: true}, {Key: "form.note", Kind: "text"}}}
	raw := answer{Question: "Quale area?", About: "form.area", Choices: list{"Un'altra cosa"}}
	if out := raw.clean(in); !slices.Equal(out.Choices, in.Form[0].Options) {
		t.Fatalf("risposte pronte: %v", out.Choices)
	}
	if got := in.missing(); !slices.Equal(got, []string{"constraint", "form.area"}) {
		t.Fatalf("mancano: %v", got)
	}
}

// Un «non lo so» non chiude il racconto: se manca un punto importante la domanda la fa Regia.
func TestCarryOn(t *testing.T) {
	in := Input{Turns: []Turn{{Said: "a", About: "goal"}, {Unknown: true}}, Missing: []string{"goal", "people", "constraint"}}
	out := Output{Fields: map[string]string{"goal": "Da chiarire", "people": "Lo sportello"}}
	out.carryOn("it", in)
	if out.About != "constraint" || out.Question != "Entro quando ti serve?" {
		t.Fatalf("domanda: %+v", out)
	}
	in.Closed = in.closed()
	out = Output{Question: "Allora, che cosa vorresti?", About: "goal", Choices: []string{"x"}, Fields: map[string]string{"people": "x", "constraint": "x"}}
	if out.carryOn("it", in); out.Question != "" || out.Choices != nil {
		t.Fatalf("insiste su ciò che la persona non sa: %+v", out)
	}
	in.Turns[1] = Turn{Said: "basta così"}
	out = Output{}
	if out.carryOn("it", in); out.Question != "" {
		t.Fatal("chi vuole fermarsi si ferma")
	}
}
