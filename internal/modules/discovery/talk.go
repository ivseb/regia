package discovery

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/sqlval"
)

// Change è una modifica a cui si arriva parlando con l'assistente, o scrivendo una risposta con parole proprie: vale
// solo quando una persona la conferma. On è la voce del quadro o la decisione che cambia, vuoto se non ne riguarda una.
// Title è la voce com'era, o la domanda di una decisione nuova; Was la scelta di prima, se se ne cambia una.
type Change struct {
	Do    string `json:"do"`
	On    string `json:"on,omitempty"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	Who   string `json:"who,omitempty"`
	Was   string `json:"was,omitempty"`
}

// ChatTopic è una voce di cui si sta parlando.
type ChatTopic struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Valid controlla i limiti di una modifica. Quale azione vale per quale voce lo controlla chi la applica.
func (c Change) Valid() bool {
	return within(c.Title, 600) && within(c.Text, 600) && within(c.Who, 240)
}

// CloseDraft chiude la bozza di una risposta: saved è ciò che la persona ha confermato, vuoto se ha lasciato perdere.
// False se la conversazione non è sua, la bozza non è l'ultima o era già chiusa.
func CloseDraft(ctx context.Context, tx pgx.Tx, id, chat string, seq int, saved []Change) (bool, error) {
	v, err := sqlval.Int32(seq)
	if err != nil {
		return false, err
	}
	raw, err := json.Marshal(append([]Change{}, saved...))
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).CloseDraft(ctx, discoverysql.CloseDraftParams{DiscoveryID: id, ChatID: chat, Seq: v, Saved: raw})
	return n == 1, err
}

// OwnNote trova l'ultima versione di una nota comune di chi chiama con quel titolo; id vuoto se non c'è.
func OwnNote(ctx context.Context, tx pgx.Tx, id, title string) (source string, version int, body string, err error) {
	r, err := discoverysql.New(tx).OwnNote(ctx, discoverysql.OwnNoteParams{DiscoveryID: &id, Title: &title})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, "", nil
	}
	return r.ID, int(r.Version), r.Body, err
}
