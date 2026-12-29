package discovery

import (
	"encoding/json"
	"testing"
)

func TestPictureRepeatsReadsOnlyRealPairs(t *testing.T) {
	closed := []PictureClosed{{State: ClosedDecided, Text: "Quando si parte?", Answer: "A giugno"}, {State: ClosedDropped, Text: "Il sito è chiuso", Fact: true}}
	items := []PictureItem{{Kind: "gap", Text: "Si parte\na giugno?"}, {Kind: "known", Text: "Si parte a giugno"}, {Kind: "known", Text: "Il sito non è aperto"}}
	want := "Già chiuse:\nN1 [deciso] Quando si parte? → A giugno\nN2 [scartata] Il sito è chiuso\n\nNuove:\nV1 Si parte a giugno?\nV2 Si parte a giugno\nV3 Il sito non è aperto\n"
	if got := repeatsText(closed, items); got != want {
		t.Fatal(got)
	}
	var raw repeatsAnswer
	if err := json.Unmarshal([]byte(`{"same":[{"new":"V1","old":"N1"},{"new":"V2","old":"N1"},{"new":" V3","old":"N2"},{"new":"V9","old":"N1"},{"new":"V1","old":"N7"},{"new":"","old":""}]}`), &raw); err != nil {
		t.Fatal(err)
	}
	// Un fatto che riporta una decisione resta fra le cose che si sanno.
	if got := raw.pairs(closed, items); len(got) != 2 || got[0] != 0 || got[2] != 1 {
		t.Fatal(got)
	}
}
