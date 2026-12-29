package discovery

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
)

// Chat è una conversazione di una persona. OwnNotes e Company sono le scelte fatte all'inizio, con il consenso.
type Chat struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	OwnNotes bool      `json:"own_notes"`
	Company  bool      `json:"company"`
	At       time.Time `json:"at"`
}

// ChatCite è il passaggio di una fonte su cui poggia una risposta. SourceID è vuoto per ciò che viene dal quaderno
// o dal resto di Regia; Ref è allora la chiave da aprire, se c'è.
type ChatCite struct {
	Number   int    `json:"number"`
	SourceID string `json:"source_id,omitempty"`
	Version  int    `json:"version,omitempty"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Ref      string `json:"ref,omitempty"`
	Quote    string `json:"quote,omitempty"`
}

// ChatRead è una voce dell'elenco di ciò che è stato letto per rispondere. Whole dice se il testo era intero.
type ChatRead struct {
	SourceID string `json:"source_id,omitempty"`
	Label    string `json:"label"`
	Whole    bool   `json:"whole"`
}

// ChatAnswer è una risposta salvata: Found è falso se nel materiale la risposta non c'è.
type ChatAnswer struct {
	Text  string     `json:"text"`
	Found bool       `json:"found"`
	Cites []ChatCite `json:"cites"`
	Read  []ChatRead `json:"read"`
	// Skipped è quante fonti non sono state lette: non c'entravano con la domanda o non ci stavano.
	Skipped int      `json:"skipped"`
	Next    []string `json:"next"`
	Cost    float64  `json:"cost"`
	// About sono le voci di cui si parla e Draft le modifiche che la persona può confermare. Closed dice che la bozza non
	// aspetta più, Saved ciò che è stato salvato. Reply è vero se la persona stava rispondendo a quelle voci.
	About  []ChatTopic `json:"about,omitempty"`
	Draft  []Change    `json:"draft,omitempty"`
	Closed bool        `json:"closed,omitempty"`
	Saved  []Change    `json:"saved,omitempty"`
	Reply  bool        `json:"reply,omitempty"`
}

// Exchange è una domanda con la sua risposta.
type Exchange struct {
	Seq      int        `json:"seq"`
	Question string     `json:"question"`
	Answer   ChatAnswer `json:"answer"`
	At       time.Time  `json:"at"`
}

// Chats elenca le conversazioni della persona, dall'ultima usata.
func Chats(ctx context.Context, tx pgx.Tx, id string) ([]Chat, error) {
	rows, err := discoverysql.New(tx).Chats(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Chat, len(rows))
	for i, r := range rows {
		out[i] = Chat{ID: r.ID, Title: r.Title, OwnNotes: r.OwnNotes, Company: r.Company, At: r.At.Time}
	}
	return out, nil
}

// LoadChat legge una conversazione della persona con le sue domande e risposte, dalla prima.
func LoadChat(ctx context.Context, tx pgx.Tx, id, chat string) (Chat, []Exchange, error) {
	q := discoverysql.New(tx)
	r, err := q.Chat(ctx, discoverysql.ChatParams{DiscoveryID: id, ID: chat})
	if err != nil {
		return Chat{}, nil, err
	}
	rows, err := q.Messages(ctx, discoverysql.MessagesParams{DiscoveryID: id, ChatID: chat})
	if err != nil {
		return Chat{}, nil, err
	}
	out := make([]Exchange, len(rows))
	for i, m := range rows {
		out[i] = Exchange{Seq: int(m.Seq), Question: m.Question, At: m.At.Time}
		if err := json.Unmarshal(m.Answer, &out[i].Answer); err != nil {
			return Chat{}, nil, err
		}
	}
	slices.Reverse(out)
	return Chat{ID: r.ID, Title: r.Title, OwnNotes: r.OwnNotes, Company: r.Company, At: r.At.Time}, out, nil
}

// StartChat crea una conversazione della persona.
func StartChat(ctx context.Context, tx pgx.Tx, id string, c Chat) error {
	return discoverysql.New(tx).InsertChat(ctx, discoverysql.InsertChatParams{DiscoveryID: id, ID: c.ID, Title: c.Title, OwnNotes: c.OwnNotes, Company: c.Company})
}

// AddExchange salva una domanda con la sua risposta; pgx.ErrNoRows se la conversazione non c'è più.
func AddExchange(ctx context.Context, tx pgx.Tx, id, chat, question string, answer ChatAnswer) (int, error) {
	raw, err := json.Marshal(answer)
	if err != nil {
		return 0, err
	}
	seq, err := discoverysql.New(tx).AddMessage(ctx, discoverysql.AddMessageParams{DiscoveryID: id, ChatID: chat, Question: question, Answer: raw})
	return int(seq), err
}

// DeleteChat elimina una conversazione della persona; false se non c'è.
func DeleteChat(ctx context.Context, tx pgx.Tx, id, chat string) (bool, error) {
	n, err := discoverysql.New(tx).DeleteChat(ctx, discoverysql.DeleteChatParams{DiscoveryID: id, ID: chat})
	return n == 1, err
}
