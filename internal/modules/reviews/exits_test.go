package reviews

import (
	"errors"
	"testing"

	"regia/internal/engine"
)

// Una voce che non potrebbe mai scrivere niente si rifiuta quando si configura: a valutazione conclusa non se ne
// accorgerebbe nessuno.
func TestOutputFieldsThatCouldNeverWrite(t *testing.T) {
	def := &Definition{Sections: []Section{{Key: "s", Questions: []Question{
		{Key: "high_risk", Label: "Il rischio è alto?", Type: QYesNo},
		{Key: "where", Label: "Dove gira?", Type: QSingle, Options: []Option{{Value: "cloud", Label: "Cloud"}}},
	}}}}
	outcomes := map[string]bool{"ok": true}
	flag := engine.FieldChoice{Key: "full_dpia", Name: "DPIA completa", DataType: "boolean"}
	choice := engine.FieldChoice{Key: "dpia", Name: "DPIA", DataType: "enum", Options: []string{"Serve", "Non serve"}}
	text := engine.FieldChoice{Key: "note", Name: "Esito", DataType: "string"}
	for name, c := range map[string]struct {
		out   OutputField
		field engine.FieldChoice
		code  string
	}{
		"yes/no answer into a yes/no field": {OutputField{Source: "answer:high_risk"}, flag, ""},
		"yes/no answer into a choice":       {OutputField{Source: "answer:high_risk", Map: map[string]string{"true": "Serve", "false": "Non serve"}}, choice, ""},
		"yes/no answer typed in words":      {OutputField{Source: "answer:high_risk", Map: map[string]string{"sì": "Serve"}}, choice, "validation.reviews.output_answer_value"},
		"single answer by its label":        {OutputField{Source: "answer:where", Map: map[string]string{"Cloud": "Serve"}}, choice, "validation.reviews.output_answer_value"},
		"outcome into a yes/no field":       {OutputField{Source: "outcome"}, flag, "validation.reviews.output_outcome_text"},
		"outcome into a text field":         {OutputField{Source: "outcome"}, text, ""},
	} {
		t.Run(name, func(t *testing.T) {
			err := validateOutputSource("output_fields[0]", c.out, c.field, def, "q")
			if err == nil {
				err = validateOutputMap("output_fields[0]", c.out, c.field, outcomes)
			}
			got := ""
			var v *engine.ValidationError
			if errors.As(err, &v) {
				got = v.Code
			} else if err != nil {
				t.Fatal(err)
			}
			if got != c.code {
				t.Errorf("code %q, want %q (%v)", got, c.code, err)
			}
		})
	}
}
