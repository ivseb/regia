package ai

import (
	"encoding/json"
	"testing"
)

func TestSimilarTitle(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Bonifico istantaneo", "bonifico  ISTANTANEO!", true},
		{"Bonifico istantaneo dall'app", "Come cliente voglio il bonifico istantaneo dall'app", true},
		{"Bonifico istantaneo", "Bonifico ricorrente", false},
		{"Come cliente voglio la ricevuta in PDF", "Come cliente voglio il limite giornaliero", false},
		{"As a customer I want a PDF receipt", "PDF receipt", true},
		{"", "x", false},
	} {
		if got := SimilarTitle(c.a, c.b); got != c.want {
			t.Errorf("SimilarTitle(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestCheckStories(t *testing.T) {
	raw := []stRaw{
		{Titolo: "Ricevuta  in PDF", Criteri: json.RawMessage(`["- La ricevuta si scarica", "", "* Contiene l'importo"]`), Punti: 3.0, Confidenza: "high"},
		{Titolo: "Limite giornaliero", Criteri: json.RawMessage(`"1. Il limite si imposta\n2) Oltre il limite il bonifico è rifiutato"`), Punti: "500"},
		{Titolo: "Come cliente voglio il bonifico istantaneo", Criteri: json.RawMessage(`["x"]`)}, // doppione dell'esistente
		{Titolo: "RICEVUTA IN PDF", Criteri: json.RawMessage(`["y"]`)},                            // doppione di un'altra proposta
		{Titolo: "Senza criteri", Criteri: json.RawMessage(`[]`)},
		{Titolo: "", Criteri: json.RawMessage(`["z"]`)},
	}
	out, skipped := checkStories(raw, []string{"Bonifico istantaneo"}, nil, true, stMaxProposals)
	if len(out) != 2 || len(skipped) != 4 {
		t.Fatalf("proposte %d, scartate %d: %+v", len(out), len(skipped), out)
	}
	// I motivi: doppione dell'esistente, doppione di un'altra proposta, senza criteri, senza titolo.
	if skipped[0].Item != 3 || skipped[0].Reason != SkipDuplicate || skipped[1].Reason != SkipDuplicate || skipped[2].Reason != SkipNoCriteria || skipped[3].Reason != SkipNoTitle {
		t.Fatalf("motivi: %+v", skipped)
	}
	if out[0].Title != "Ricevuta in PDF" || out[0].Criteria != "- La ricevuta si scarica\n- Contiene l'importo" || out[0].Points == nil || *out[0].Points != 3 || out[0].Confidence != "alta" {
		t.Fatalf("prima proposta: %+v", out[0])
	}
	if out[1].Criteria != "- Il limite si imposta\n- Oltre il limite il bonifico è rifiutato" || out[1].Points != nil || out[1].Confidence != "bassa" {
		t.Fatalf("seconda proposta: %+v", out[1])
	}
	// Senza il campo dei punti la stima non si tiene.
	if out, _ := checkStories(raw[:1], nil, nil, false, stMaxProposals); out[0].Points != nil {
		t.Fatalf("punti senza il campo: %v", *out[0].Points)
	}
	// Al massimo dieci.
	var many []stRaw
	for _, w := range []string{"alfa", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta", "iota", "kappa", "lambda", "omicron"} {
		many = append(many, stRaw{Titolo: "Funzione " + w, Criteri: json.RawMessage(`["ok"]`)})
	}
	if out, skipped := checkStories(many, nil, nil, false, stMaxProposals); len(out) != 10 || len(skipped) != 2 {
		t.Fatalf("limite: %d proposte, %d scartate", len(out), len(skipped))
	}
}
