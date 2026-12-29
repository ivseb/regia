package discovery

import (
	"reflect"
	"strings"
	"testing"
)

func TestDraftKeepsOnlyWhatFitsItsEntry(t *testing.T) {
	talk := &Talk{Entries: []TalkEntry{{Code: "D1"}, {Code: "C1"}, {Code: "Q1"}, {Code: "Q2"}, {Code: "F1"}, {Code: "S1"}}}
	out := Answer{About: []string{"D1", "D9", "D1"}, Draft: []TalkChange{
		{Do: "decide", On: "D1", Text: "Si parte a giugno."},
		{Do: "decide", On: "D1", Text: "Il tetto resta quello."},
		{Do: "decide", On: "Q1", Text: "Risponde il centralino."},
		{Do: "ask", On: "Q2", Title: "Da chiedere", Text: "Va chiesto a Fabio.", Who: "Fabio"},
		{Do: "ask", On: "D1", Title: "Quanto costa?", Text: "Non si sa quanto costa.", Who: "Fabio"},
		{Do: "ask", Text: "Nessuna domanda qui"},
		{Do: "answer", On: "C1", Text: "Sì"},
		{Do: "correct", On: "S1", Text: "A settembre."},
		{Do: "reject", On: "F1"},
		{Do: "decide", On: "D7", Text: "Una scelta su una voce che non esiste."},
		{Do: "delete", On: "F1", Text: "x"},
		{Do: "reject"},
	}}
	cleanTalk(&out, talk)
	want := []TalkChange{
		{Do: "decide", On: "D1", Text: "Si parte a giugno. Il tetto resta quello."},
		{Do: "answer", On: "Q1", Text: "Risponde il centralino."},
		{Do: "ask", On: "Q2", Who: "Fabio"},
		{Do: "ask", Text: "Quanto costa?", Who: "Fabio"},
		{Do: "confirm", On: "C1", Text: "Sì"},
		{Do: "decide", On: "S1", Text: "A settembre."},
		{Do: "reject", On: "F1"},
		{Do: "decide", Text: "Una scelta su una voce che non esiste."},
	}
	if !reflect.DeepEqual(out.Draft, want) || !reflect.DeepEqual(out.About, []string{"D1"}) {
		t.Fatalf("%v\n%+v", out.About, out.Draft)
	}
}

func TestTalkSaysWhatIsOpenAndWhatIsPending(t *testing.T) {
	var b strings.Builder
	addTalkNow(&b, &Talk{Open: []string{"D2"}, Focus: []string{"D1"}, Reply: true, Draft: []TalkChange{{Do: "decide", On: "D1", Text: "Giugno"}}})
	for _, want := range []string{"decide D1:", "aperta sullo schermo: D2", "scelto di parlare di: D1", "Sta rispondendo a D1."} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("manca %q in %s", want, b.String())
		}
	}
}
