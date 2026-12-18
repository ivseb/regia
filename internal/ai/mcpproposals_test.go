package ai

import (
	"encoding/json"
	"testing"
)

// I controlli dei casi di test valgono anche per le proposte del client MCP: senza titolo, senza
// passi, doppioni (anche delle proposte aperte) e oltre il limite, ognuno con il suo motivo.
func TestCheckTestCases(t *testing.T) {
	var raw []tcRaw
	if err := json.Unmarshal([]byte(`[
		{"title":"IBAN errato","steps":[{"action":"Inserisci un IBAN errato","expected":"Errore"}],"confidence":"high"},
		{"title":"iban  ERRATO!","steps":[{"action":"x"}]},
		{"title":"Caso esistente","steps":[{"action":"x"}]},
		{"title":"Senza passi","steps":[{"action":"  "}]},
		{"title":"","steps":[{"action":"x"}]},
		{"title":"Oltre","steps":[{"action":"x"}]}
	]`), &raw); err != nil {
		t.Fatal(err)
	}
	out, skipped := checkTestCases(raw, []string{"caso esistente"}, nil, 1)
	if len(out) != 1 || out[0].Confidence != "high" || len(out[0].Steps) != 1 {
		t.Fatalf("proposte: %+v", out)
	}
	want := []Skipped{{2, "iban  ERRATO!", SkipDuplicate}, {3, "Caso esistente", SkipDuplicate}, {4, "Senza passi", SkipNoSteps}, {5, "", SkipNoTitle}, {6, "Oltre", SkipOverLimit}}
	if len(skipped) != len(want) {
		t.Fatalf("scartate: %+v", skipped)
	}
	for i := range want {
		if skipped[i] != want[i] {
			t.Fatalf("scartata %d: %+v, attesa %+v", i, skipped[i], want[i])
		}
	}
}

// Impatti: applicazione inesistente, già impattata, già proposta, ripetuta; la confidenza «high»
// senza asset né richieste simili scende a «medium».
func TestCheckImpactsReasons(t *testing.T) {
	pay := &impApp{id: "p", key: "APP-1", name: "Pagamenti"}
	crm := &impApp{id: "c", key: "APP-2", name: "CRM"}
	doc := &impApp{id: "d", key: "APP-3", name: "Documenti"}
	f := &impFacts{apps: map[string]*impApp{"p": pay, "c": crm, "d": doc},
		byRef:    map[string]*impApp{"app-1": pay, "app-2": crm, "app-3": doc, "pay": pay},
		impacted: map[string]bool{"c": true}, proposed: map[string]bool{"d": true}, asset: map[string][]string{}, similar: map[string][]string{}}
	raw := []impRaw{{Application: "PAY", Sources: []string{"text"}, Confidence: "high"}, {Application: "APP-9"}, {Application: "app-2"},
		{Application: "APP-3"}, {Application: "APP-1"}}
	out, skipped := checkImpacts(raw, f, nil, 8)
	if len(out) != 1 || out[0].ApplicationKey != "APP-1" || out[0].Confidence != "medium" {
		t.Fatalf("proposte: %+v", out)
	}
	reasons := []string{SkipUnknownApp, SkipImpacted, SkipDuplicate, SkipDuplicate}
	if len(skipped) != len(reasons) {
		t.Fatalf("scartate: %+v", skipped)
	}
	for i, r := range reasons {
		if skipped[i].Reason != r || skipped[i].Item != i+2 {
			t.Fatalf("scartata %d: %+v", i, skipped[i])
		}
	}
}
