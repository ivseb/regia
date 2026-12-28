package discovery

import (
	"strings"
	"testing"
)

// Un quadro scritto prima delle tre righe in cima ha solo il riassunto: chi lo rilegge deve trovare comunque il senso.
func TestPictureTextReadsOldAndNewPictures(t *testing.T) {
	old := PictureText(Picture{PictureContent: PictureContent{Brief: "Troppe chiamate."}})
	if old != "In breve: Troppe chiamate.\n" {
		t.Errorf("%q", old)
	}
	text := PictureText(Picture{PictureContent: PictureContent{Problem: "Troppe chiamate.", Asked: "Un'app.", Blocks: "Il sistema è chiuso.",
		Items: []PictureItem{{Kind: "gap", Text: "Chi risponde?", Who: "Marta"}, {Kind: "insight", Text: "Scartata", Mark: "dropped"}}}})
	for _, want := range []string{"Il problema: Troppe chiamate.\n", "Si chiede: Un'app.\n", "Che cosa blocca: Il sistema è chiuso.\n", "Non si sa: Chi risponde? (da chiedere a Marta)"} {
		if !strings.Contains(text, want) {
			t.Errorf("manca %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "In breve") || strings.Contains(text, "Scartata") {
		t.Errorf("di troppo in:\n%s", text)
	}
}

func TestConfirmedInsightKeepsItsWords(t *testing.T) {
	items := []PictureItem{{ID: "a", Kind: "insight", Text: "Riscritta", Why: "Altro motivo"}, {ID: "b", Kind: "insight", Text: "Riscritta anche questa"}}
	marks := []PictureItem{{ID: "a", Kind: "insight", Text: "Manca un servizio", Why: "Cambia i tempi", Mark: "kept"}, {ID: "b", Kind: "insight", Text: "Era diversa", Mark: "asked"}}
	got := applyMarks(items, marks)
	if got[0].Text != "Manca un servizio" || got[0].Why != "Cambia i tempi" || got[0].Mark != "kept" {
		t.Errorf("la deduzione confermata ha cambiato parole: %+v", got[0])
	}
	if got[1].Text != "Riscritta anche questa" {
		t.Errorf("una deduzione ancora aperta segue il quadro nuovo: %+v", got[1])
	}
}
