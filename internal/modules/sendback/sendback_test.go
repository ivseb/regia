package sendback

import "testing"

// La fase di ritorno: la scelta in configurazione vince; senza scelta vale «Da ridecidere» se il processo
// ce l'ha; altrimenti non è configurata (l'azione lo dice).
func TestFaseDiRitornoEffettiva(t *testing.T) {
	con := []string{"Bozza", "In esecuzione", "Da ridecidere"}
	senza := []string{"Bozza", "In esecuzione"}
	for _, c := range []struct {
		scelta string
		fasi   []string
		want   string
	}{
		{"", con, "Da ridecidere"},
		{"", senza, ""},
		{"in esecuzione", senza, "In esecuzione"},
		{"Sospesa", senza, ""}, // scelta una fase che non c'è più: non configurato
	} {
		if got := effective(c.scelta, c.fasi); got != c.want {
			t.Errorf("effective(%q, %v) = %q, voglio %q", c.scelta, c.fasi, got, c.want)
		}
	}
}

func TestAlternativeSistemate(t *testing.T) {
	neg := int64(-1)
	if _, err := cleanAlternatives([]Alternative{{Text: "x", CostCents: &neg}}); err == nil {
		t.Error("un costo negativo non è ammesso")
	}
	out, err := cleanAlternatives([]Alternative{{Text: "  "}, {Text: " una "}})
	if err != nil || len(out) != 1 || out[0].Text != "una" {
		t.Errorf("le righe vuote si scartano: %v %v", out, err)
	}
}
