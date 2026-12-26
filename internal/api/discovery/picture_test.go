package discovery

import (
	"strconv"
	"strings"
	"testing"
	"time"

	dai "regia/internal/ai/discovery"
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
	big.choose([]dsc.AssistantSource{src("povera", 140000), src("ricca", 90000), src("mai letta", 150000)}, append(append(found("povera", 1), found("ricca", 9)...), discarded))
	if len(big.in.Texts) != 2 || len(big.skipped) != 1 || big.skipped[0] != "mai letta" {
		t.Fatalf("testi %d, lasciati fuori %v", len(big.in.Texts), big.skipped)
	}
	if big.in.Texts[0].Body != "" || len(big.in.Texts[0].Points) != 1 || big.in.Texts[1].Body == "" {
		t.Fatal("lo spazio non è andato alla fonte più ricca")
	}
}

// Con decine di riunioni nemmeno i punti ci stanno: ogni fonte resta, con meno punti e senza le parole esatte, che si
// ritrovano comunque nella citazione.
func TestPictureFitsHundredsOfTexts(t *testing.T) {
	points := map[string][]dai.PicturePoint{}
	for i := range 150 {
		n := 4 + i%20
		for range n {
			points[strconv.Itoa(i)] = append(points[strconv.Itoa(i)], dai.PicturePoint{Text: strings.Repeat("t", 130), Quote: strings.Repeat("q", 80)})
		}
	}
	if !fitPoints(points) {
		t.Fatal("le parole esatte dovevano restare fuori")
	}
	size := 0
	for id, list := range points {
		if len(list) < 4 || list[0].Quote == "" {
			t.Fatalf("la fonte %s ha perso punti che ci stavano, o le sue citazioni: %d", id, len(list))
		}
		size += len(list) * 130
	}
	if len(points) != 150 || size > pictureRunes {
		t.Fatalf("%d fonti, %d caratteri", len(points), size)
	}
}
