package masking

import (
	"strings"
	"testing"
)

func TestMasker(t *testing.T) {
	m := New([]string{"Mario Rossi", "Anna", "Ed", "Mario Rossi"})
	in := "Mario Rossi (mario.rossi@esempio.it, +39 333 1234567) e Anna; Annalisa no. CF RSSMRA80A01H501U, IBAN IT60 X054 2811 1010 0000 0123 456. Data 2026-11-27, DEM-12."
	out := m.Mask(in)
	for _, s := range []string{"Mario Rossi", "mario.rossi@", "333 1234567", "RSSMRA80A01H501U", "IT60 X054"} {
		if strings.Contains(out, s) {
			t.Errorf("non mascherato %q: %s", s, out)
		}
	}
	for _, s := range []string{"[persona-1]", "[persona-2]", "Annalisa", "2026-11-27", "DEM-12", "[email-1]", "[telefono-1]", "[codice-fiscale-1]", "[iban-1]"} {
		if !strings.Contains(out, s) {
			t.Errorf("manca %q: %s", s, out)
		}
	}
	if back := m.Unmask(out); back != in {
		t.Fatalf("smascheramento:\n%s\n%s", back, in)
	}
	// Lo stesso valore ha sempre lo stesso segnaposto; un segnaposto sconosciuto resta.
	if m.Mask("Mario Rossi") != "[persona-1]" || m.Unmask("[persona-9]") != "[persona-9]" {
		t.Fatal("segnaposto non stabili")
	}
	var none *Masker
	if none.Mask("Mario Rossi") != "Mario Rossi" {
		t.Fatal("Masker nil")
	}
}
