package incidents

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/risk/internal/incidentsql"
)

// Storia delle bozze delle notifiche normative (migrazione 0088). La bozza
// preparata dall'assistente e rivista dalla persona si salva come versione, con il testo e i
// campi del modello; da lì in poi anche le bozze salvate a mano diventano versioni, così la storia
// resta completa. Senza bozze dell'assistente il modulo resta com'era: SaveDraft non scrive
// versioni. La notifica non si invia da Regia: ogni versione si esporta (Markdown o JSON).

// Fonti di una versione.
const (
	DraftByAssistant = "assistant"
	DraftByPerson    = "person"
)

// NoticeField è un campo del modello di notifica com'è stato salvato.
type NoticeField struct {
	Num    string `json:"num"`
	Name   string `json:"name"`
	Value  string `json:"value"`
	Status string `json:"status"` // compilato | da_verificare | mancante
	Source string `json:"source,omitempty"`
	Hint   string `json:"hint,omitempty"`
}

// DraftVersion è una versione salvata della bozza di una notifica.
type DraftVersion struct {
	Version   int           `json:"version"`
	Content   string        `json:"content"`
	Fields    []NoticeField `json:"fields"`
	Source    string        `json:"source"`
	CreatedBy string        `json:"created_by"`
	CreatedAt time.Time     `json:"created_at"`
}

// hasDraftVersions dice se la notifica ha già una storia di bozze (iniziata dall'assistente).
func hasDraftVersions(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return incidentsql.New(tx).HasDraftVersions(ctx, id)
}
