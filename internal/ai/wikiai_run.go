package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/ai/masking"
	"regia/internal/ai/tools"
	"regia/internal/ai/wiki"
	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/clip"
)

// finishWikiRun chiude l'aggiornamento (anche se il contesto è annullato) e avvisa la persona di un
// errore una volta sola, finché un aggiornamento non torna a riuscire (niente avvisi ripetuti
// ogni ora con l'aggiornamento automatico).
func (s *Service) finishWikiRun(ctx context.Context, tenantID, memberID string, run *WikiRun) {
	bg := context.WithoutCancel(ctx)
	_ = s.WikiTx(bg, tenantID, memberID, false, func(tx pgx.Tx) error {
		prev, err := wiki.GetState(bg, tx, memberID)
		if err != nil {
			return err
		}
		if err := wiki.Finish(bg, tx, memberID, run.Outcome, run.Error, len(run.Pages), run.Note); err != nil {
			return err
		}
		if run.Outcome == "error" && prev.LastOutcome != "error" {
			_, err := notify.EmitDirectPayload(bg, tx, notify.KindAI, []string{memberID}, wikiFailedNotice{Event: "wiki_failed", Code: run.Error})
			return err
		}
		return nil
	})
}

// failWikiRun segna l'aggiornamento come fallito con il codice dell'errore.
func failWikiRun(run *WikiRun, err error) (*WikiRun, error) {
	run.Outcome = "error"
	var ae *Error
	if errors.As(err, &ae) {
		run.Error = ae.Code
	} else {
		run.Error = ErrorCode(err)
	}
	return run, err
}

// wikiReadout è ciò che la lettura iniziale dell'aggiornamento mette insieme.
type wikiReadout struct {
	target *Target
	src    *wikiSourcesOut
	pages  []wiki.Page
	names  []string
}

// loadWikiSources legge fornitore, fonti nuove, pagine attuali e nomi da mascherare con i permessi della persona.
func (s *Service) loadWikiSources(ctx context.Context, tenantID, memberID string, actor engine.Actor, force bool) (*wikiReadout, error) {
	ws := &wikiReadout{}
	err := s.WikiTx(ctx, tenantID, memberID, true, func(tx pgx.Tx) error {
		var err error
		if ws.target, _, err = s.Resolve(ctx, tx, FeatureWiki); err != nil {
			return err
		}
		if !ws.target.Tools {
			return &Error{Status: 409, Code: "ai.wiki_no_tools", Msg: "il modello della wiki non sa usare gli strumenti: l'amministratore deve sceglierne un altro"}
		}
		st, err := wiki.GetState(ctx, tx, memberID)
		if err != nil {
			return err
		}
		since := st.LastRunAt
		if force {
			since = nil
		}
		if ws.src, err = s.gatherWiki(ctx, tx, actor, since); err != nil {
			return err
		}
		if ws.pages, err = wiki.All(ctx, tx, memberID); err != nil {
			return err
		}
		if ws.target.Mask {
			ws.names, err = aisql.New(tx).MemberNames(ctx)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return ws, nil
}

// wikiLoop è lo stato dei giri con il modello per l'aggiornamento della wiki.
type wikiLoop struct {
	tenantID string
	memberID string
	actor    engine.Actor
	target   *Target
	masker   *masking.Masker
	specs    []ToolSpec
	system   string
	env      tools.Env
	start    time.Time
	meta     CallMeta
	msgs     []Message
	writes   int
}

// runWikiLoop alterna modello e strumenti finché il modello conclude; le pagine scritte vanno in run.
func (s *Service) runWikiLoop(ctx context.Context, l *wikiLoop, run *WikiRun) error {
	for step := 0; ; step++ {
		req := Request{System: l.system, Messages: l.msgs, Tools: l.specs, MaxTokens: 8000}
		if step == wikiMaxSteps-1 {
			req.Tools = nil
		}
		resp, err := s.Call(ctx, l.target, req, l.meta)
		if err != nil {
			return err
		}
		l.msgs = append(l.msgs, resp.Message)
		if len(resp.Message.ToolCalls) == 0 || req.Tools == nil {
			run.Note = clip.Runes(strings.TrimSpace(l.masker.Unmask(resp.Message.Text)), 1000)
			return nil
		}
		results := make([]ToolResult, 0, len(resp.Message.ToolCalls))
		for _, call := range resp.Message.ToolCalls {
			input := json.RawMessage(l.masker.Unmask(string(call.Input)))
			text, isErr := s.runWikiCall(ctx, l, run, call, input)
			results = append(results, ToolResult{CallID: call.ID, Content: l.masker.Mask(text), IsError: isErr})
		}
		l.msgs = append(l.msgs, Message{Role: RoleUser, ToolResults: results})
	}
}

// runWikiCall esegue una chiamata: la scrittura di una pagina (con il limite) o una lettura con i permessi della persona.
func (s *Service) runWikiCall(ctx context.Context, l *wikiLoop, run *WikiRun, call ToolCall, input json.RawMessage) (string, bool) {
	if call.Name == wikiWriteTool.Name {
		if l.writes >= wikiMaxWrites {
			return "limite di pagine scritte per questo aggiornamento raggiunto: concludi", true
		}
		title, msg, err := s.wikiWrite(ctx, l.tenantID, l.memberID, input, l.start)
		if err != nil {
			return msg, true
		}
		l.writes++
		run.Pages = appendOnce(run.Pages, title)
		return msg, false
	}
	if t, ok := s.o.Tools.Get(call.Name); !ok || t.Write {
		return "strumento non disponibile nell'aggiornamento della wiki", true
	}
	res, err := s.o.Tools.Prepare(ctx, l.env, call.Name, input)
	if err != nil {
		return toolError(err), true
	}
	return res.Text, false
}
