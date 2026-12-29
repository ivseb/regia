package masking

import "strings"

// Stream smaschera il testo in arrivo e lo passa avanti a pezzi. Un segnaposto spezzato
// fra due pezzi («[perso» + «na-1]») resta in attesa finché non è completo.
type Stream struct {
	masker *Masker
	acc    strings.Builder
	sent   int
	emit   func(string)
}

// NewStream prepara uno Stream; emit riceve i pezzi già smascherati. Il masker può essere nil.
func NewStream(m *Masker, emit func(string)) *Stream { return &Stream{masker: m, emit: emit} }

// Add aggiunge un pezzo arrivato dal modello e passa avanti ciò che è completo.
func (t *Stream) Add(s string) {
	t.acc.WriteString(s)
	full := t.acc.String()
	safe := full
	if i := strings.LastIndexByte(full, '['); i >= 0 && !strings.Contains(full[i:], "]") {
		safe = full[:i]
	}
	out := t.masker.Unmask(safe)
	if len(out) > t.sent {
		t.emit(out[t.sent:])
		t.sent = len(out)
	}
}
