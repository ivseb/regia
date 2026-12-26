package discovery

import (
	"strings"
	"testing"
	"time"

	dsc "regia/internal/modules/discovery"
)

// Quando il materiale non ci sta intero, ogni fonte letta entra almeno con i suoi passaggi e lo spazio va a quelle da
// cui è uscito di più; una fonte mai letta e troppo lunga si dichiara lasciata fuori.
func TestPictureChoosesWhatFits(t *testing.T) {
	at := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	src := func(id string, size int) dsc.AssistantSource {
		return dsc.AssistantSource{ID: id, Title: id, Version: 1, At: at, Body: strings.Repeat("a", size)}
	}
	found := func(id string, n int) (out []dsc.Suggestion) {
		for range n {
			out = append(out, dsc.Suggestion{SourceID: id, Text: "Un punto", Quote: "parole esatte"})
		}
		return
	}
	small := &pictureRun{}
	small.choose([]dsc.AssistantSource{src("breve", 1000), src("lunga", 60000)}, found("lunga", 3))
	if len(small.in.Texts) != 2 || small.in.Texts[0].Body == "" || small.in.Texts[1].Body == "" {
		t.Fatal("con poco materiale i testi vanno interi")
	}
	big := &pictureRun{}
	discarded := dsc.Suggestion{SourceID: "ricca", Text: "Scartato", State: "discarded"}
	big.choose([]dsc.AssistantSource{src("povera", 100000), src("ricca", 90000), src("mai letta", 110000)}, append(append(found("povera", 1), found("ricca", 9)...), discarded))
	if len(big.in.Texts) != 2 || len(big.skipped) != 1 || big.skipped[0] != "mai letta" {
		t.Fatalf("testi %d, lasciati fuori %v", len(big.in.Texts), big.skipped)
	}
	if big.in.Texts[0].Body != "" || len(big.in.Texts[0].Points) != 1 || big.in.Texts[1].Body == "" {
		t.Fatal("lo spazio non è andato alla fonte più ricca")
	}
}
