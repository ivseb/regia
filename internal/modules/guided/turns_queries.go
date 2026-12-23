package guided

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/guided/internal/guidedsql"
)

// Turn è uno scambio del racconto: ciò che la persona ha detto, la risposta dell'AI e la domanda che resta aperta.
type Turn struct {
	N        int    `json:"n"`
	Author   string `json:"author"`
	AuthorID string `json:"author_id"`
	Said     string `json:"said"`
	Unknown  bool   `json:"unknown"`
	File     string `json:"file,omitempty"`
	FileText string `json:"-"`
	Reply    string `json:"reply"`
	Question string `json:"question"`
	// About è il campo della richiesta di cui parla la domanda.
	About   string   `json:"about"`
	Choices []string `json:"choices"`
	// AskWho e AskText: chi potrebbe sapere ciò che la persona non sa, e il messaggio da mandargli.
	AskWho  string    `json:"ask_who,omitempty"`
	AskText string    `json:"ask_text,omitempty"`
	At      time.Time `json:"at"`
	Cost    float64   `json:"-"`
}

// Turns elenca gli scambi di una bozza, dal primo.
func Turns(ctx context.Context, tx pgx.Tx, draftID string) ([]Turn, error) {
	rows, err := guidedsql.New(tx).Turns(ctx, draftID)
	if err != nil {
		return nil, err
	}
	out := make([]Turn, len(rows))
	for i, r := range rows {
		out[i] = Turn{N: int(r.N), Author: r.Author, AuthorID: r.AuthorID, Said: r.Said, Unknown: r.Unknown, File: r.FileName, FileText: r.FileText,
			Reply: r.Reply, Question: r.Question, About: r.About, Choices: r.Choices, AskWho: r.AskWho, AskText: r.AskText, At: r.At}
	}
	return out, nil
}

// InsertTurn salva uno scambio.
func InsertTurn(ctx context.Context, tx pgx.Tx, draftID string, t Turn) error {
	choices := t.Choices
	if choices == nil {
		choices = []string{}
	}
	return guidedsql.New(tx).InsertTurn(ctx, guidedsql.InsertTurnParams{DraftID: draftID, N: int32(t.N), AuthorID: t.AuthorID, Said: t.Said, Unknown: t.Unknown,
		FileName: t.File, FileText: t.FileText, Reply: t.Reply, Question: t.Question, About: t.About, Choices: choices, AskWho: t.AskWho, AskText: t.AskText, CostUsd: t.Cost})
}

// EditedFields sono i campi che le persone hanno scritto o corretto a mano almeno una volta.
func EditedFields(ctx context.Context, tx pgx.Tx, draftID string) (map[string]bool, error) {
	rows, err := guidedsql.New(tx).EditedFields(ctx, draftID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, f := range rows {
		out[f] = true
	}
	return out, nil
}
