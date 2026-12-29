package discovery

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/sqlval"
)

// Gli stati di una domanda a cui l'assistente non ha ancora risposto; una risposta data non ha stato.
const (
	AnswerRunning = "running"
	AnswerFailed  = "failed"
)

// AnswerBeat è ogni quanto chi lavora a una risposta segnala che è vivo. Se manca da answerLost il servizio si è
// riavviato a metà lavoro e la risposta non arriverà più.
const (
	AnswerBeat = 2 * time.Second
	answerLost = 30 * time.Second
)

// ExchangeRef indica una domanda: la Discovery, la conversazione e il numero.
type ExchangeRef struct {
	Discovery, Chat string
	Seq             int
}

// Reply è l'ultima risposta che la persona ha scritto a una voce, con quello che l'assistente ne ha capito.
type Reply struct {
	Item     string   `json:"item"`
	Chat     string   `json:"chat"`
	Exchange Exchange `json:"exchange"`
}

func exchangeOf(seq int32, question string, raw []byte, at time.Time) (Exchange, error) {
	x := Exchange{Seq: int(seq), Question: question, At: at}
	if err := json.Unmarshal(raw, &x.Answer); err != nil {
		return x, err
	}
	if x.Answer.State == AnswerRunning && time.Since(at) > answerLost {
		x.Answer.State, x.Answer.Error = AnswerFailed, "interrupted"
	}
	return x, nil
}

// AddExchange salva una domanda, con la risposta o in attesa di averla, al posto di quelle rimaste senza;
// pgx.ErrNoRows se la conversazione non c'è più.
func AddExchange(ctx context.Context, tx pgx.Tx, id, chat, question string, answer ChatAnswer) (int, error) {
	raw, err := json.Marshal(answer)
	if err != nil {
		return 0, err
	}
	q := discoverysql.New(tx)
	if err := q.DropUnanswered(ctx, discoverysql.DropUnansweredParams{DiscoveryID: id, ChatID: chat}); err != nil {
		return 0, err
	}
	seq, err := q.AddMessage(ctx, discoverysql.AddMessageParams{DiscoveryID: id, ChatID: chat, Question: question, Answer: raw})
	return int(seq), err
}

// BeatExchange segnala che si sta ancora lavorando alla risposta; false se la persona l'ha interrotta.
func BeatExchange(ctx context.Context, tx pgx.Tx, x ExchangeRef) (bool, error) {
	seq, err := sqlval.Int32(x.Seq)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).BeatMessage(ctx, discoverysql.BeatMessageParams{DiscoveryID: x.Discovery, ChatID: x.Chat, Seq: seq})
	return n == 1, err
}

// FinishExchange salva la risposta attesa, o il motivo per cui non c'è. Se nel frattempo la persona ha interrotto o
// cancellato la conversazione non resta niente.
func FinishExchange(ctx context.Context, tx pgx.Tx, x ExchangeRef, answer ChatAnswer) error {
	seq, err := sqlval.Int32(x.Seq)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	_, err = discoverysql.New(tx).FinishMessage(ctx, discoverysql.FinishMessageParams{DiscoveryID: x.Discovery, ChatID: x.Chat, Seq: seq, Answer: raw})
	return err
}

// StopExchange toglie una domanda ancora in attesa, e la conversazione se era la prima; false se ha già una risposta.
func StopExchange(ctx context.Context, tx pgx.Tx, x ExchangeRef) (bool, error) {
	seq, err := sqlval.Int32(x.Seq)
	if err != nil {
		return false, err
	}
	q := discoverysql.New(tx)
	n, err := q.StopMessage(ctx, discoverysql.StopMessageParams{DiscoveryID: x.Discovery, ChatID: x.Chat, Seq: seq})
	if err != nil || n == 0 {
		return false, err
	}
	return true, q.DeleteEmptyChat(ctx, discoverysql.DeleteEmptyChatParams{DiscoveryID: x.Discovery, ID: x.Chat})
}

// Replies sono le risposte che la persona ha scritto alle voci, una per voce: così le ritrova cambiando pagina.
func Replies(ctx context.Context, tx pgx.Tx, id string) ([]Reply, error) {
	rows, err := discoverysql.New(tx).Replies(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Reply, len(rows))
	for i, r := range rows {
		x, err := exchangeOf(r.Seq, r.Question, r.Answer, r.At.Time)
		if err != nil {
			return nil, err
		}
		out[i] = Reply{Item: x.Answer.On, Chat: r.ChatID, Exchange: x}
	}
	return out, nil
}
