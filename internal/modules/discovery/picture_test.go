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
