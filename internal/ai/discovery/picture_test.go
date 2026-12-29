package discovery

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPictureKeepsOnlyWhatStandsOnRealLines(t *testing.T) {
	in := PictureInput{Goal: "App per i clienti",
		Texts: []PictureText{
			{Title: "Primo incontro", Body: "[00:12] Marta: la voglio a marzo\nServono le foto\n" + strings.Repeat("x\n", 7) + "decima riga"},
			{Title: "Verbale lungo", Points: []PicturePoint{{Text: "I tecnici dicono giugno", Quote: "prima di giugno no", Moment: "03:10"}}},
		},
		Before: []PictureBefore{{ID: "old", Kind: "known", Text: "Servono le foto"}, {ID: "shut", Kind: "insight", Text: "Serve un ponte", Settled: true}},
	}
	text, lines, codes := pictureText(in)
	for _, want := range []string{"1.2: Servono le foto", "2.1: I tecnici dicono giugno — «prima di giugno no»", "Q1 [fatto] Servono le foto", "Già chiuse, da non riproporre:\nN1 [deduzione] Serve un ponte"} {
		if !strings.Contains(text, want) {
			t.Errorf("manca %q in:\n%s", want, text)
		}
	}
	item := func(kind, raw string) (PictureItem, bool) {
		t.Helper()
		var it pictureItem
		if err := json.Unmarshal([]byte(raw), &it); err != nil {
			t.Fatal(err)
		}
		return it.item(kind, lines, codes)
	}
	// Il numero di riga può arrivare senza virgolette: 1.10 è la decima riga, non la prima.
	got, ok := item("known", `{"was":"Q1","area":"Foto","text":"Servono le foto","refs":[1.10,"1.2","9.9","1.2"]}`)
	if !ok || got.Was != "old" || len(got.Refs) != 2 || got.Refs[0].Quote != "decima riga" {
		t.Fatalf("%+v %v", got, ok)
	}
	got, ok = item("conflict", `{"was":"Q1","question":"Quando?","sides":[{"text":"Marzo","who":"Marta","refs":["1.1"]},{"text":"Giugno","refs":["2.1"]}]}`)
	if !ok || got.Was != "" || got.Text != "Quando?" || got.Parts[0].Refs[0].Moment != "00:12" || got.Parts[1].Refs[0] != (PictureRef{Text: 1, Quote: "prima di giugno no", Moment: "03:10"}) {
		t.Fatalf("%+v %v", got, ok)
	}
	got, ok = item("conflict", `{"question":"Quando?","sides":[{"text":"Marzo","who":"Marta","refs":["1.1"]},{"text":"Giugno","who":"marta","refs":["2.1"]}]}`)
	if !ok || got.Kind != "gap" || got.Who != "Marta" || len(got.Parts) != 0 || len(got.Refs) != 2 {
		t.Fatalf("una persona sola non è in disaccordo: %+v %v", got, ok)
	}
	for _, c := range [][2]string{
		{"known", `{"text":"Inventato","refs":["7.1"]}`},
		{"conflict", `{"question":"Quando?","sides":[{"text":"Marzo","refs":["1.1"]},{"text":"Mai","refs":["8.8"]}]}`},
		{"insight", `{"text":"Un indizio solo","clues":[{"text":"Foto","refs":["1.2"]}]}`},
		{"insight", `{"was":"N1","text":"Serve un ponte","clues":[{"text":"Foto","refs":["1.2"]},{"text":"Marzo","refs":["1.1"]}]}`},
		{"gap", `{"text":" "}`},
	} {
		if x, ok := item(c[0], c[1]); ok {
			t.Errorf("tenuta una voce che non regge: %+v", x)
		}
	}
	if _, ok := item("gap", `{"text":"Chi risponde il sabato?"}`); !ok {
		t.Error("una domanda nuova non ha bisogno di una riga")
	}
}
