package lifecycle

import (
	"testing"

	"regia/internal/engine/core"
	"regia/internal/engine/process"
)

// La conferma dei passaggi importanti: quella scritta nel processo vince; senza, la chiede l'arrivo in
// una fase annullata o in una fase finale senza uscita, non una chiusura che si può riaprire.
func TestConfirmOf(t *testing.T) {
	states := []core.State{
		{Name: "Aperto", Category: "todo"},
		{Name: "In corso", Category: "in_progress"},
		{Name: "Chiuso", Category: "done"},
		{Name: "Fatto", Category: "done"},
		{Name: "Annullato", Category: "cancelled", OffPath: true},
	}
	w := &core.Workflow{Transitions: []core.Transition{
		{From: []string{"Aperto"}, To: "In corso", Label: "Avvia", Confirm: process.ConfirmStart},
		{From: []string{"In corso"}, To: "Chiuso", Label: "Chiudi"},
		{From: []string{"In corso"}, To: "Fatto", Label: "Completa"},
		{From: []string{"Fatto"}, To: "In corso", Label: "Riapri"},
		{From: []string{"Aperto", "In corso"}, To: "Annullato", Label: "Annulla"},
		{From: []string{"Aperto"}, To: "Annullato", Label: "Scarta", Confirm: process.ConfirmNone},
		{From: []string{"In corso"}, To: "Aperto", Label: "Rimanda"},
	}}
	want := map[string]string{"Avvia": process.ConfirmStart, "Chiudi": process.ConfirmClose, "Completa": "", "Riapri": "", "Annulla": process.ConfirmCancel, "Scarta": "", "Rimanda": ""}
	for _, tr := range w.Transitions {
		if got := confirmOf(w, states, tr); got != want[tr.Label] {
			t.Errorf("%s: conferma %q, attesa %q", tr.Label, got, want[tr.Label])
		}
	}
	for _, v := range []string{"", "start", "close", "cancel", "reject", "none"} {
		if !process.ValidConfirm(v) {
			t.Errorf("%q deve essere valida", v)
		}
	}
	if process.ValidConfirm("sempre") {
		t.Error("«sempre» non è una conferma valida")
	}
}
