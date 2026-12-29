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

// Chi ha ricevuto una domanda la ritrova con le parole con cui gli è stata mandata.
func TestAskedQuestionKeepsItsWords(t *testing.T) {
	got := applyMarks([]PictureItem{{ID: "a", Kind: "gap", Text: "Dove finiscono i dati, e chi l'ha controllato?", Who: "Marta"}},
		[]PictureItem{{ID: "a", Kind: "gap", Text: "Dove finiscono i dati?", Who: "Rocco", Mark: "asked"}})[0]
	if got.Text != "Dove finiscono i dati?" || got.Who != "Rocco" {
		t.Errorf("%+v", got)
	}
}

// Una deduzione confermata si ripropone solo quando c'è sotto un testo che chi l'ha confermata non aveva.
func TestConfirmedInsightOffersTheVersionFromNewSources(t *testing.T) {
	on := func(text string, sources ...string) PictureItem {
		x := PictureItem{ID: "a", Kind: "insight", Text: text}
		for _, s := range sources {
			x.Parts = append(x.Parts, PicturePart{Text: s, Cites: []PictureCite{{SourceID: s}}})
		}
		return x
	}
	for name, c := range map[string]struct {
		now   PictureItem
		mark  string
		offer bool
	}{
		"testo nuovo sotto":     {on("Riscritta", "uno", "due"), "kept", true},
		"solo parole diverse":   {on("Riscritta", "uno"), "kept", false},
		"stesse parole":         {on("Confermata", "uno", "due"), "kept", false},
		"già nel documento":     {on("Riscritta", "uno", "due"), "done", false},
		"scartata: non ritorna": {on("Riscritta", "uno", "due"), "dropped", false},
	} {
		mark := on("Confermata", "uno")
		mark.Mark = c.mark
		got := applyMarks([]PictureItem{c.now}, []PictureItem{mark})[0]
		if (got.Newer != nil) != c.offer || c.offer && (got.Newer.Text != "Riscritta" || got.Text != "Confermata") {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
