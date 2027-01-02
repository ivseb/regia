package discovery

import (
	"context"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	dai "regia/internal/ai/discovery"
	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
)

// question è una domanda pronta per il modello, già salvata nella sua conversazione in attesa della risposta.
type question struct {
	ref     dsc.ExchangeRef
	in      dai.AskInput
	docs    askDocs
	book    *talkBook
	waiting dsc.ChatAnswer
}

// ask salva una domanda e la affida all'assistente, che ci lavora per conto suo: chi l'ha scritta può cambiare pagina o
// chiuderla, e la risposta la ritrova nella conversazione.
func (a *assistRun) ask() (askResponse, error) {
	text := strings.TrimSpace(a.in.Text)
	if !dsc.Valid(text, questionRunes) {
		return askResponse{}, errAssistInput
	}
	q := question{in: dai.AskInput{Question: text}}
	var out askResponse
	err := a.s.discoveryTx(a.e, false, func(tx pgx.Tx) error {
		h, chat, past, err := a.conversation(tx)
		if err != nil {
			return err
		}
		if err := a.usable(tx); err != nil {
			return err
		}
		q.in.Goal = h.Purpose()
		for _, x := range past[max(0, len(past)-historyTurns):] {
			q.in.History = append(q.in.History, dai.Turn{Question: x.Question, Answer: saidBefore(x)})
		}
		q.waiting = dsc.ChatAnswer{State: dsc.AnswerRunning, Cites: []dsc.ChatCite{}, Read: []dsc.ChatRead{}, Next: []string{}}
		// Chi legge soltanto fa domande; chi può modificare ragiona sulle voci e ne può uscire una bozza.
		if h.Access != "read" {
			if q.book, err = a.talk(tx, past); err != nil {
				return err
			}
			q.in.Talk = &q.book.talk
			if q.book.talk.Reply {
				q.waiting.Reply, q.waiting.On = true, q.book.topics[q.book.talk.Focus[0]].id
			}
		}
		if q.docs, q.in.Page, err = a.gather(tx, h, q.book != nil); err != nil {
			return err
		}
		q.in.Docs = q.docs.docs
		if chat.ID == "" {
			if chat, err = chatStart(tx, a.e, a.id, a.in); err != nil {
				return err
			}
		}
		seq, err := dsc.AddExchange(a.e.ctx, tx, a.id, chat.ID, text, q.waiting)
		q.ref = dsc.ExchangeRef{Discovery: a.id, Chat: chat.ID, Seq: seq}
		out = askResponse{Chat: chat, Exchange: dsc.Exchange{Seq: seq, Question: text, Answer: q.waiting, At: time.Now()}}
		return err
	})
	if err != nil {
		return out, err
	}
	// La richiesta della pagina finisce qui: il lavoro non deve finire con lei.
	a.e.ctx = context.WithoutCancel(a.e.ctx)
	go a.answer(q)
	return out, nil
}

// conversation apre la Discovery e la conversazione, con le domande che hanno già una risposta.
func (a *assistRun) conversation(tx pgx.Tx) (h discoveryHead, chat dsc.Chat, past []dsc.Exchange, err error) {
	if h, err = a.open(tx, false); err != nil {
		return
	}
	if a.in.Chat == "" {
		if !a.in.Consent {
			err = engine.ErrForbidden
		}
		return
	}
	if !engine.IsUUID(a.in.Chat) {
		err = engine.ErrNotFound
		return
	}
	chat, all, err := dsc.LoadChat(a.e.ctx, tx, a.id, a.in.Chat)
	if err != nil {
		return
	}
	for _, x := range all {
		switch x.Answer.State {
		case dsc.AnswerRunning:
			// Due domande insieme nella stessa conversazione si perderebbero a vicenda il filo.
			return h, chat, nil, engine.ErrConflict
		case "":
			past = append(past, x)
		}
	}
	a.in.OwnNotes, a.in.Company = chat.OwnNotes, chat.Company
	return
}

// usable dice subito, prima di mettersi in attesa, se l'AI è spenta o la spesa del mese è finita.
func (a *assistRun) usable(tx pgx.Tx) error {
	if _, _, err := a.s.Assistant.Resolve(a.e.ctx, tx, ai.FeatureDiscovery); err != nil {
		return err
	}
	if a.run.Room <= 0 {
		return dai.ErrBudget
	}
	return nil
}

// answer chiama il modello e salva la risposta, o il motivo per cui non c'è.
func (a *assistRun) answer(q question) {
	defer func() {
		// Fuori da una richiesta un errore imprevisto fermerebbe tutto il servizio.
		if v := recover(); v != nil {
			a.s.Log.Error("panic mentre l'assistente di Discovery rispondeva", "discovery", a.id)
		}
	}()
	ctx, cancel := context.WithTimeout(a.e.ctx, a.limit)
	defer cancel()
	a.startWatch(ctx, cancel, q.ref)
	found, failure := a.s.discoveryAI().Ask(ctx, a.run, q.in)
	cancel()
	answer := q.waiting
	answer.State, answer.Text, answer.Found, answer.Next = "", found.Text, found.Found, found.Next
	answer.Cites, answer.Read, answer.Skipped, answer.Cost = q.docs.cited(found.Cites), q.docs.read, q.docs.skipped, a.run.Cost
	if q.book != nil {
		q.book.result(found, &answer)
	}
	err := a.close("ask", len(q.in.Docs), failure, func(tx pgx.Tx) error {
		if err := stillReadable(tx, a.e, a.id, answer.Cites); err != nil {
			return err
		}
		return dsc.FinishExchange(a.e.ctx, tx, q.ref, answer)
	})
	if err == nil {
		return
	}
	failed := q.waiting
	failed.State, failed.Error, failed.Cost = dsc.AnswerFailed, failureCode(err), a.run.Cost
	if err := a.s.discoveryTx(a.e, false, func(tx pgx.Tx) error {
		return dsc.FinishExchange(a.e.ctx, tx, q.ref, failed)
	}); ignoreGone(err) != nil {
		a.s.Log.Warn("risposta di Discovery non salvata", "error", err)
	}
}

func (a *assistRun) startWatch(ctx context.Context, cancel context.CancelFunc, x dsc.ExchangeRef) {
	// La copia deve precedere la goroutine: una risposta immediata può già
	// cambiare il contesto e i moduli dell'ambiente durante il salvataggio.
	go a.s.watchAnswer(ctx, cancel, x, *a.e)
}

// watchAnswer segnala che si sta lavorando alla risposta e smette di aspettare il modello quando la persona interrompe.
func (s *Server) watchAnswer(ctx context.Context, cancel context.CancelFunc, x dsc.ExchangeRef, e discoveryEnv) {
	e.ctx = ctx
	t := time.NewTicker(dsc.AnswerBeat)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		alive := true
		err := s.discoveryTx(&e, false, func(tx pgx.Tx) (err error) {
			alive, err = dsc.BeatExchange(ctx, tx, x)
			return err
		})
		if err != nil && ctx.Err() == nil {
			s.Log.Warn("attesa di una risposta di Discovery", "error", err)
		}
		if err == nil && !alive {
			cancel()
			return
		}
	}
}

// stop interrompe una domanda in attesa: non ne resta traccia, e chi lavorava alla risposta se ne accorge da sé.
func (a *assistRun) stop() (stopResponse, error) {
	if !engine.IsUUID(a.in.Chat) {
		return stopResponse{}, engine.ErrNotFound
	}
	var out stopResponse
	err := a.s.discoveryTx(a.e, false, func(tx pgx.Tx) (err error) {
		if _, err = a.e.load(tx, a.id, false); err != nil {
			return err
		}
		out.Stopped, err = dsc.StopExchange(a.e.ctx, tx, dsc.ExchangeRef{Discovery: a.id, Chat: a.in.Chat, Seq: a.in.Seq})
		return err
	})
	return out, err
}
