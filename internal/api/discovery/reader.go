package discovery

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	dai "regia/internal/ai/discovery"
	"regia/internal/ai/queue"
	"regia/internal/api/shared"
	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
	"regia/internal/platform/i18n"
	"regia/internal/platform/telemetry"
)

const (
	// readersAtOnce: quante letture insieme, perché venti trascrizioni caricate di fila non occupino il servizio AI.
	readersAtOnce = 3
	readingTries  = 2
	// readingTime comprende l'attesa in coda, quando il modello gira su un computer della rete interna.
	readingTime = 30 * time.Minute
	// maxInterruptions: oltre questi tentativi una lettura interrotta si chiude, altrimenti resterebbe in corso per sempre.
	maxInterruptions = 3
)

var readingSlots = make(chan struct{}, readersAtOnce)

// RunReadings legge a intervalli il materiale in coda e quello nuovo delle Discovery con la lettura automatica, e
// riprende le ricerche nel codice e i quadri rimasti in coda.
func RunReadings(state *shared.State) func(context.Context, time.Duration, *slog.Logger) {
	s := &Server{state}
	return func(ctx context.Context, interval time.Duration, log *slog.Logger) {
		if interval <= 0 {
			return
		}
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := telemetry.Run(ctx, "discovery_readings", s.readDue); err != nil {
					log.Warn("lettura del materiale delle Discovery", "error", err)
				} else if n > 0 {
					log.Info("materiale delle Discovery letto", "count", n)
				}
				// Una ricerca nel codice o un quadro possono durare minuti: non devono fermare le letture.
				s.lookSoon(ctx)
				s.pictureSoon(ctx)
				s.documentSoon(ctx)
				s.nameSoon(ctx)
			}
		}
	}
}

// readSoon avvia subito le letture in coda, senza aspettare il prossimo giro.
func (s *Server) readSoon(ctx context.Context) {
	go func() {
		if _, err := s.readDue(context.WithoutCancel(ctx)); err != nil {
			s.Log.Warn("lettura del materiale delle Discovery", "error", err)
		}
		// Un quadro può aspettare proprio queste letture.
		s.pictureSoon(ctx)
	}()
}

// readDue legge finché c'è qualcosa in coda; se le letture insieme sono già al massimo lascia fare a quelle in corso.
func (s *Server) readDue(ctx context.Context) (int, error) {
	if s.Assistant == nil {
		return 0, nil
	}
	select {
	case readingSlots <- struct{}{}:
		defer func() { <-readingSlots }()
	default:
		return 0, nil
	}
	done := 0
	down := map[string]bool{}
	for ctx.Err() == nil {
		due, err := dsc.DueReadings(ctx, s.DB.Owner, 200)
		if err != nil {
			return done, err
		}
		worked := false
		for _, d := range due {
			if down[d.TenantID] {
				continue
			}
			ok, err := s.readOne(ctx, d)
			if errors.Is(err, errAiDown) {
				down[d.TenantID], worked = true, true
				break
			}
			if err != nil {
				return done, err
			}
			if ok {
				worked = true
				done++
				break
			}
		}
		if !worked {
			return done, nil
		}
	}
	return done, nil
}

// readOne legge una fonte a nome di chi l'ha chiesto; false se l'ha già presa un'altra replica o non si può più leggere.
func (s *Server) readOne(ctx context.Context, d dsc.DueReading) (bool, error) {
	ctx, cancel := context.WithTimeout(queue.Background(ctx), readingTime)
	defer cancel()
	if d.Tries >= maxInterruptions {
		return false, dsc.AbandonReading(ctx, s.DB.Owner, d, "timeout")
	}
	actor, lang, err := s.Assistant.MemberActor(ctx, d.TenantID, d.MemberID)
	if errors.Is(err, ai.ErrForbidden) {
		return false, dsc.AbandonReading(ctx, s.DB.Owner, d, "access")
	}
	if err != nil {
		return false, err
	}
	e := &discoveryEnv{ctx: i18n.WithLang(ctx, lang), actor: actor, p: &auth.Principal{TenantID: d.TenantID, MemberID: d.MemberID, AccountID: actor.AccountID, MemberType: "standard"}}
	in, room, ok, err := s.claimReading(e, d)
	if err != nil && ignoreGone(err) == nil {
		return false, dsc.AbandonReading(ctx, s.DB.Owner, d, "access")
	}
	if err != nil || !ok {
		return false, err
	}
	defer s.keepLease(ctx, func(ctx context.Context) error { return dsc.KeepReading(ctx, s.DB.Owner, d) })()
	run := &dai.Run{TenantID: d.TenantID, Actor: actor, Lang: lang, Room: room}
	found, failure := s.discoveryAI().Read(ctx, run, in)
	// L'esito si scrive anche se il tempo è finito: altrimenti la lettura resterebbe in corso fino alla scadenza.
	e.ctx = context.WithoutCancel(e.ctx)
	if err := ignoreGone(s.finishReading(e, d, run, found, failure)); err != nil {
		return true, err
	}
	if waitsForAI(failure, run) {
		return false, errAiDown
	}
	return true, nil
}

// errAiDown ferma il giro per un'organizzazione: se il suo servizio AI non risponde, provare tutto il resto della
// coda sarebbe solo attesa.
var errAiDown = errors.New("il servizio AI non risponde")

// waitsForAI dice se conviene aspettare che il servizio AI torni. Se il lavoro è già costato qualcosa no: ripeterlo da
// solo potrebbe costare di nuovo senza che nessuno lo sappia.
func waitsForAI(err error, run *dai.Run) bool { return ai.Down(err) && run.Cost == 0 }

// ignoreGone: una Discovery eliminata, spenta o non più visibile a chi ha chiesto la lettura non è un guasto.
func ignoreGone(err error) error {
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
		return nil
	}
	return err
}

// claimReading prende la lettura e raccoglie testo, argomenti e proposte già valutate della stessa fonte.
func (s *Server) claimReading(e *discoveryEnv, d dsc.DueReading) (in dai.ReadInput, room float64, ok bool, err error) {
	err = s.discoveryTx(e, false, func(tx pgx.Tx) error {
		h, err := e.writable(tx, d.DiscoveryID, false)
		if err != nil {
			return err
		}
		source, err := dsc.SourceForAssistant(e.ctx, tx, d.DiscoveryID, d.SourceID)
		if err != nil {
			return err
		}
		if source.Private || source.Version != d.Version {
			return nil
		}
		if ok, err = dsc.ClaimReading(e.ctx, tx, d); err != nil || !ok {
			return err
		}
		in = dai.ReadInput{Goal: h.Purpose(), Title: source.Title, Body: source.Body}
		book, err := dsc.LoadNotebook(e.ctx, tx, d.DiscoveryID)
		if err != nil {
			return err
		}
		in.Topics = topicsForAI(book.Topics)
		judged, err := dsc.Suggestions(e.ctx, tx, d.DiscoveryID, d.SourceID, false)
		if err != nil {
			return err
		}
		for _, g := range judged {
			if g.State != "new" {
				in.Judged = append(in.Judged, g.Text)
			}
		}
		if in.Proposed, err = proposedTopics(tx, e, d); err != nil {
			return err
		}
		state, err := dsc.LoadAssistant(e.ctx, tx, d.DiscoveryID)
		room = state.Limit - state.Spent
		return err
	})
	return in, room, ok && err == nil, err
}

// proposedTopics sono i titoli proposti dalle altre fonti e non ancora confermati: chi legge la successiva li riusa,
// altrimenti lo stesso argomento si chiamerebbe in un modo diverso per ogni file.
func proposedTopics(tx pgx.Tx, e *discoveryEnv, d dsc.DueReading) ([]string, error) {
	open, err := dsc.Suggestions(e.ctx, tx, d.DiscoveryID, "", true)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, g := range open {
		if g.SourceID != d.SourceID && g.NewTopic != "" && !slices.Contains(out, g.NewTopic) {
			out = append(out, g.NewTopic)
		}
	}
	return out, nil
}

// finishReading salva ciò che la lettura ha trovato, o il motivo per cui non è riuscita, e quanto è costata.
func (s *Server) finishReading(e *discoveryEnv, d dsc.DueReading, run *dai.Run, found []dai.Finding, failure error) error {
	return s.discoveryTx(e, false, func(tx pgx.Tx) error {
		if run.Cost > 0 || run.Tokens > 0 {
			if err := dsc.AddUse(e.ctx, tx, d.DiscoveryID, "read", run.Cost, run.Tokens); err != nil {
				return err
			}
		}
		if waitsForAI(failure, run) {
			return dsc.PauseReading(e.ctx, tx, d, failureCode(failure))
		}
		if failure != nil {
			state, reason := "failed", failureCode(failure)
			if d.Tries+1 < readingTries && reason == "ai.discovery_answer" {
				state = "asked"
			}
			return dsc.FinishReading(e.ctx, tx, d, state, reason)
		}
		source, err := dsc.SourceForAssistant(e.ctx, tx, d.DiscoveryID, d.SourceID)
		if err != nil {
			return err
		}
		// Tornata personale mentre si leggeva: le proposte la mostrerebbero al gruppo.
		if source.Private {
			return dsc.FinishReading(e.ctx, tx, d, "failed", "private")
		}
		if err := dsc.StoreSuggestions(e.ctx, tx, d.DiscoveryID, suggestionsFrom(found), d.SourceID, d.Version); err != nil {
			return err
		}
		if err := dsc.FinishReading(e.ctx, tx, d, "done", ""); err != nil {
			return err
		}
		if len(found) > 0 {
			if err := dsc.Touch(e.ctx, tx, d.DiscoveryID); err != nil {
				return err
			}
		}
		return e.auditDiscovery(tx, d.DiscoveryID, "ai.read", assistantAudit{Tokens: run.Tokens, Sources: 1})
	})
}

func suggestionsFrom(found []dai.Finding) []dsc.Suggestion {
	out := make([]dsc.Suggestion, len(found))
	for i, f := range found {
		out[i] = dsc.Suggestion{Kind: f.Kind, LeadKind: f.LeadKind, TopicID: f.TopicID, NewTopic: f.NewTopic, Text: f.Text, Why: f.Why, Quote: f.Quote, Moment: f.Moment}
	}
	return out
}

func topicsForAI(topics []dsc.Topic) []dai.Topic {
	out := make([]dai.Topic, len(topics))
	for i, t := range topics {
		out[i] = dai.Topic{ID: t.ID, Title: t.Title, Known: t.Known, State: t.State}
	}
	return out
}

// failureCode è il codice con cui l'interfaccia spiega perché l'AI non ha finito.
func failureCode(err error) string {
	var known *ai.Error
	if errors.As(err, &known) {
		return known.Code
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if ai.Down(err) {
		return "ai.provider_down"
	}
	return ai.ErrorCode(err)
}
