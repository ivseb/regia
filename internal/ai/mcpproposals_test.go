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
		{"titolo":"IBAN errato","passi":[{"azione":"Inserisci un IBAN errato","atteso":"Errore"}],"confidenza":"high"},
		{"titolo":"iban  ERRATO!","passi":[{"azione":"x"}]},
		{"titolo":"Caso esistente","passi":[{"azione":"x"}]},
		{"titolo":"Senza passi","passi":[{"azione":"  "}]},
		{"titolo":"","passi":[{"azione":"x"}]},
		{"titolo":"Oltre","passi":[{"azione":"x"}]}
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

// Impatti: applicazione inesistente, già impattata, già proposta, ripetuta; la confidenza «alta»
// senza asset né richieste simili scende a «media».
func TestCheckImpactsMotivi(t *testing.T) {
	pay := &impApp{id: "p", key: "APP-1", name: "Pagamenti"}
	crm := &impApp{id: "c", key: "APP-2", name: "CRM"}
	doc := &impApp{id: "d", key: "APP-3", name: "Documenti"}
	f := &impFacts{apps: map[string]*impApp{"p": pay, "c": crm, "d": doc},
		byRef:    map[string]*impApp{"app-1": pay, "app-2": crm, "app-3": doc, "pay": pay},
		impacted: map[string]bool{"c": true}, proposed: map[string]bool{"d": true}, asset: map[string][]string{}, similar: map[string][]string{}}
	raw := []impRaw{{Applicazione: "PAY", Fonti: []string{"testo"}, Confidenza: "alta"}, {Applicazione: "APP-9"}, {Applicazione: "app-2"},
		{Applicazione: "APP-3"}, {Applicazione: "APP-1"}}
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
