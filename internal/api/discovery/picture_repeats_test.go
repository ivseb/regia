package discovery

import (
	"testing"
	"time"

	dai "regia/internal/ai/discovery"
	dsc "regia/internal/modules/discovery"
)

func TestPictureRepeatsKeepWhatPeopleSaid(t *testing.T) {
	day := func(d int) *time.Time { at := time.Date(2026, 12, d, 9, 0, 0, 0, time.UTC); return &at }
	chosen := 0
	r := &pictureRun{
		closed: closedItems([]dsc.PictureItem{
			{ID: "sent", Kind: "gap", Text: "Dove finiscono i dati?", Who: "Rocco", Mark: "asked", MarkedAt: day(10)},
			{ID: "no", Kind: "insight", Text: "Serve un turno serale", Mark: "dropped", MarkedAt: day(10)},
			{ID: "told", Kind: "gap", Text: "Chi risponde il sabato?", Answer: "Il centralino", Mark: "done", MarkedAt: day(10)},
			{ID: "shut", Kind: "conflict", Text: "Quando si parte?", Mark: "done", MarkedAt: day(10)},
		}, []dsc.Decision{{Question: "Quando si parte?", Options: []dsc.Option{{Text: "A giugno"}}, Chosen: &chosen, DecidedAt: day(12)}, {Question: "Chi paga?"}}),
		refs: []dsc.AssistantSource{{Title: "Primo incontro", Kind: "note", At: *day(1)}, {Title: "Secondo incontro", Kind: "note", At: *day(20)}, {Title: "Risposte di Marta · 20/12/2026", Kind: "note", At: *day(20)}},
	}
	if len(r.closed) != 4 || r.closed[0].Answer != "A giugno" || r.closed[1].State != dai.ClosedAsked || !r.closed[1].Waits || r.closed[2].Waits || r.closed[3].State != dai.ClosedAnswered {
		t.Fatalf("%+v", r.closed)
	}
	from := func(text int) []dai.PictureRef { return []dai.PictureRef{{Text: text}} }
	found := dai.Picture{Items: []dai.PictureItem{
		{Kind: "gap", Text: "I dati dove vanno a finire?"},
		{Kind: "gap", Text: "Ancora i dati: dove finiscono?"},
		{Kind: "insight", Text: "Manca un turno la sera", Parts: []dai.PicturePart{{Refs: from(0)}, {Refs: from(1)}}},
		{Kind: "conflict", Text: "Si parte a giugno o a settembre?", Parts: []dai.PicturePart{{Refs: from(0)}, {Refs: from(1)}}},
		{Kind: "gap", Text: "Il sabato chi risponde?", Refs: from(2)},
		{Kind: "gap", Text: "Quanto costa?"},
	}}
	got, repeats := r.settle(found, map[int]closedItem{0: r.closed[1], 1: r.closed[1], 2: r.closed[2], 3: r.closed[0], 4: r.closed[3]})
	if len(got.Items) != 3 || repeats != 4 {
		t.Fatalf("%d %+v", repeats, got.Items)
	}
	// La domanda già mandata continua con la voce segnata; la scelta torna perché la riapre un incontro successivo.
	if got.Items[0].Was != "sent" || got.Items[1].Kind != "conflict" || got.Items[2].Text != "Quanto costa?" {
		t.Fatalf("%+v", got.Items)
	}
}
