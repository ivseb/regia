package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/ai/masking"
	"regia/internal/ai/tools"
	"regia/internal/ai/wiki"
	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
)

// AskEvent è un evento della risposta mentre arriva (streaming):
//   - text: un pezzo del testo del giro in corso (già smascherato);
//   - tool: l'assistente usa uno strumento;
//   - step: il testo arrivato finora era un passaggio intermedio prima degli strumenti, e la
//     risposta ricomincia.
type AskEvent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	Tool string `json:"tool,omitempty"`
}

// Ask fa una domanda all'assistente. lang è la lingua della persona («it», «en»).
func (s *Service) Ask(ctx context.Context, tenantID string, actor engine.Actor, lang string, in AskInput) (*AskResult, error) {
	return s.AskStream(ctx, tenantID, actor, lang, in, nil)
}

// AskStream è Ask con gli eventi della risposta mentre arriva (emit può essere nil).
func (s *Service) AskStream(ctx context.Context, tenantID string, actor engine.Actor, lang string, in AskInput, emit func(AskEvent)) (*AskResult, error) {
	in.Question = strings.TrimSpace(in.Question)
	if in.Question == "" || utf8.RuneCountInString(in.Question) > maxQuestion {
		return nil, invalid("question", "ai.question_invalid", "scrivi una domanda (al massimo 4000 caratteri)")
	}
	if len(in.Items) > tools.MaxItems {
		return nil, invalid("items", "ai.items_invalid", "scegli al massimo 8 elementi")
	}
	if actor.MemberID == "" {
		return nil, ErrForbidden
	}
	ac, err := s.loadAskContext(ctx, tenantID, actor, in)
	if err != nil {
		return nil, err
	}
	target, conv := ac.target, ac.conv
	var masker *masking.Masker
	if target.Mask {
		masker = masking.New(ac.names)
	}
	env := tools.Env{TenantID: tenantID, Actor: actor, Discovery: ac.discovery}
	if ac.items, ac.itemText, err = s.o.Tools.ReadItems(ctx, env, in.Items); err != nil {
		return nil, err
	}
	system, specs := s.askSystemPrompt(target, masker, env, ac.catalog, lang)
	msgs := s.askMessages(ctx, tenantID, actor, lang, ac, masker, in.Question)

	// Conversazione nuova: si crea prima della prima chiamata, così il registro la cita. Se la
	// domanda non arriva a una risposta, la conversazione nuova e vuota si toglie.
	fresh := false
	defer func() {
		if fresh {
			_ = s.o.DB.InTenant(context.WithoutCancel(ctx), tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
				return aisql.New(tx).DeleteEmptyConversation(ctx, conv.ID)
			})
		}
	}()
	if conv == nil {
		fresh = true
		conv = &Conversation{ID: db.NewID(), Title: clipTitle(in.Question)}
		if err := s.createAskConversation(ctx, tenantID, actor, conv); err != nil {
			return nil, err
		}
	}

	turn := &askTurn{tenantID: tenantID, actor: actor, lang: lang, target: target, system: system, specs: specs,
		masker: masker, convID: conv.ID, emit: emit, env: env, msgs: msgs, items: ac.items}
	turn.addRefs(ac.items)
	var answer string
	for step := 0; ; step++ {
		a, done, err := s.runAskStep(ctx, turn, step)
		if err != nil {
			return nil, err
		}
		if done {
			answer = a
			break
		}
	}
	if strings.TrimSpace(answer) == "" {
		answer = emptyText(lang)
	}
	// Restano solo i link agli elementi che la risposta cita (o tutti, se non ne cita).
	cited := citedRefs(answer, turn.refs)

	var out AskResult
	if err := s.storeAskExchange(ctx, tenantID, conv, in.Question, answer, cited, turn, &out); err != nil {
		return nil, err
	}
	fresh = false
	out.Conversation = *conv
	return &out, nil
}

// askContext è ciò che la lettura iniziale, con i permessi di chi chiede, mette insieme prima
// di chiamare il modello.
type askContext struct {
	target  *Target
	conv    *Conversation
	history []ChatMessage
	names   []string
	wctx    string
	catalog string
	// discovery: si possono leggere le Discovery visibili a chi chiede.
	discovery bool
	// items e itemText: gli elementi scelti da chi chiede e il loro testo, letto adesso.
	items    []tools.Ref
	itemText string
}

// loadAskContext legge in sola lettura fornitore, wiki personale, conversazione, catalogo e nomi da mascherare.
func (s *Service) loadAskContext(ctx context.Context, tenantID string, actor engine.Actor, in AskInput) (*askContext, error) {
	ac := &askContext{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		var settings Settings
		if ac.target, settings, err = s.Resolve(ctx, tx, FeatureAssistant); err != nil {
			return err
		}
		// Chi ha spento l'AI delle Discovery non vuole che il loro materiale arrivi al modello, nemmeno da qui.
		if in.Session && !settings.Routes[FeatureDiscovery].Disabled {
			off, err := modules.Off(ctx, tx)
			if err != nil {
				return err
			}
			ac.discovery = !off["discovery"]
		}
		// Le pagine pertinenti della wiki personale entrano come dato con la domanda.
		if ac.wctx, err = wikiContext(ctx, tx, actor.MemberID, in.Question, wiki.Cited(in.Question)); err != nil {
			return err
		}
		if in.ConversationID != "" {
			if !uuidRe.MatchString(in.ConversationID) {
				return ErrNotFound
			}
			if ac.conv, err = convOwned(ctx, tx, actor.MemberID, in.ConversationID); err != nil {
				return err
			}
			if ac.history, err = loadMessages(ctx, tx, ac.conv.ID, 0); err != nil {
				return err
			}
		}
		if ac.target.Tools && s.o.Tools != nil {
			if ac.catalog, err = tools.Catalog(ctx, tx); err != nil {
				return err
			}
		}
		if ac.target.Mask {
			ac.names, err = aisql.New(tx).MemberNames(ctx)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return ac, nil
}

// askSystemPrompt mette istruzioni, linguaggio di query e catalogo prima, identici fra le
// domande dello stesso tenant: restano nella cache del prompt del fornitore.
func (s *Service) askSystemPrompt(target *Target, masker *masking.Masker, env tools.Env, catalog, lang string) (string, []ToolSpec) {
	system := fmt.Sprintf(systemPrompt, langName(lang), tools.ItemsRules)
	var specs []ToolSpec
	if target.Tools && s.o.Tools != nil {
		for _, t := range s.o.Tools.ForChat(env) {
			specs = append(specs, ToolSpec{Name: t.Name, Description: t.Description, Schema: t.Schema})
		}
		system += "\n\n" + queryLanguage + "\n\n" + tools.Data("catalog", masker.Mask(catalog))
	} else {
		system += noToolsPrompt
	}
	return system, specs
}

// askMessages costruisce i messaggi mascherati: storia (con il riassunto), poi la domanda con la wiki.
func (s *Service) askMessages(ctx context.Context, tenantID string, actor engine.Actor, lang string, ac *askContext, masker *masking.Masker, question string) []Message {
	history := ac.history
	var summary string
	if ac.conv != nil {
		summary, history = s.conversationSummary(ctx, tenantID, actor, lang, ac.conv.ID, history)
	}
	msgs := withSummary(historyMessages(history), summary)
	for i := range msgs {
		msgs[i].Text = masker.Mask(msgs[i].Text)
	}
	q := question
	if ac.wctx != "" {
		q = ac.wctx + "\n\n" + q
	}
	if ac.itemText != "" {
		q = ac.itemText + "\n\n" + q
	}
	return append(msgs, Message{Role: RoleUser, Text: masker.Mask(q)})
}

// createAskConversation salva la conversazione nuova e ne riporta le date nell'oggetto.
func (s *Service) createAskConversation(ctx context.Context, tenantID string, actor engine.Actor, conv *Conversation) error {
	return s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		r, err := aisql.New(tx).CreateConversation(ctx, aisql.CreateConversationParams{ID: conv.ID, MemberID: actor.MemberID, Title: conv.Title})
		conv.CreatedAt, conv.UpdatedAt = r.CreatedAt, r.UpdatedAt
		return err
	})
}

// askTurn è lo stato di una domanda fra un giro e l'altro con il modello.
type askTurn struct {
	tenantID  string
	actor     engine.Actor
	lang      string
	target    *Target
	system    string
	specs     []ToolSpec
	masker    *masking.Masker
	convID    string
	emit      func(AskEvent)
	env       tools.Env
	msgs      []Message
	refs      []tools.Ref
	proposals []string
	used      []string
	elemIDs   []string
	// items: gli elementi di cui si sta parlando, salvati con la domanda.
	items []tools.Ref
}

// addRefs aggiunge gli elementi citati dagli strumenti, senza doppioni.
func (t *askTurn) addRefs(rs []tools.Ref) {
	for _, r := range rs {
		if r.Key != "" && !slices.ContainsFunc(t.refs, func(x tools.Ref) bool { return x.ID == r.ID }) {
			t.refs = append(t.refs, r)
			// Una Discovery non è un elemento: nel registro delle chiamate vanno solo gli elementi.
			if r.Type != tools.ToolDiscovery {
				t.elemIDs = append(t.elemIDs, r.ID)
			}
		}
	}
}

// runAskStep fa un giro con il modello; done indica che la risposta è completa.
func (s *Service) runAskStep(ctx context.Context, t *askTurn, step int) (answer string, done bool, err error) {
	req := Request{System: t.system, Messages: t.msgs, Tools: t.specs, MaxTokens: 16000}
	if step == maxSteps-1 {
		// Ultimo giro: niente più strumenti, si risponde con ciò che si è letto.
		req.Tools = nil
	}
	var onText func(string)
	if t.emit != nil {
		if step > 0 {
			t.emit(AskEvent{Type: "step"})
		}
		onText = masking.NewStream(t.masker, func(text string) { t.emit(AskEvent{Type: "text", Text: text}) }).Add
	}
	resp, err := s.CallStream(ctx, t.target, req, CallMeta{TenantID: t.tenantID, Actor: t.actor, ConversationID: t.convID, ElementIDs: t.elemIDs}, onText)
	if err != nil {
		return "", false, err
	}
	t.msgs = append(t.msgs, resp.Message)
	if resp.Stop == StopRefusal && strings.TrimSpace(resp.Message.Text) == "" {
		return refusalText(t.lang), true, nil
	}
	if len(resp.Message.ToolCalls) == 0 || req.Tools == nil {
		return t.masker.Unmask(resp.Message.Text), true, nil
	}
	results, err := s.runAskTools(ctx, t, resp.Message.ToolCalls)
	if err != nil {
		return "", false, err
	}
	t.msgs = append(t.msgs, Message{Role: RoleUser, ToolResults: results})
	return "", false, nil
}

// runAskTools esegue le chiamate agli strumenti con i permessi della persona; le scritture diventano proposte.
func (s *Service) runAskTools(ctx context.Context, t *askTurn, calls []ToolCall) ([]ToolResult, error) {
	results := make([]ToolResult, 0, len(calls))
	for _, call := range calls {
		t.used = appendOnce(t.used, call.Name)
		if t.emit != nil {
			t.emit(AskEvent{Type: "tool", Tool: call.Name})
		}
		input := json.RawMessage(t.masker.Unmask(string(call.Input)))
		res, err := s.o.Tools.Prepare(ctx, t.env, call.Name, input)
		if err != nil {
			results = append(results, ToolResult{CallID: call.ID, Content: t.masker.Mask(toolError(err)), IsError: true})
			var ie *tools.InputError
			if !errors.As(err, &ie) && !errors.Is(err, engine.ErrNotFound) && !errors.Is(err, engine.ErrForbidden) {
				s.o.Log.Warn("strumento dell'assistente", "tool", call.Name, "error", err)
			}
			continue
		}
		t.addRefs(res.Refs)
		text := res.Text
		if tl, _ := s.o.Tools.Get(call.Name); tl.Write {
			id, err := s.saveProposal(ctx, t.tenantID, t.actor, t.convID, call.Name, res)
			if err != nil {
				return nil, err
			}
			t.proposals = append(t.proposals, id)
			text = "Proposta preparata, NON ancora applicata: " + res.Summary + ". La persona la vede nel pannello e può confermarla o rifiutarla."
		}
		results = append(results, ToolResult{CallID: call.ID, Content: t.masker.Mask(text)})
	}
	return results, nil
}

// storeAskExchange salva domanda e risposta nella conversazione e riempie il risultato.
func (s *Service) storeAskExchange(ctx context.Context, tenantID string, conv *Conversation, question, answer string, cited []tools.Ref, t *askTurn, out *AskResult) error {
	return s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := aisql.New(tx)
		seq, err := q.LastMessageSeq(ctx, conv.ID)
		if err != nil {
			return err
		}
		uq, _ := json.Marshal(storedContent{Text: question, Refs: t.items})
		ua, _ := json.Marshal(storedContent{Text: answer, Refs: cited, Proposals: t.proposals, Tools: t.used})
		if err := q.AddExchange(ctx, aisql.AddExchangeParams{ConversationID: conv.ID, Seq: seq + 1, Question: uq, Answer: ua}); err != nil {
			return err
		}
		if conv.UpdatedAt, err = q.TouchConversation(ctx, conv.ID); err != nil {
			return err
		}
		if out.Messages, err = loadMessages(ctx, tx, conv.ID, seq+1); err != nil {
			return err
		}
		out.Status, err = s.StatusFor(ctx, tx)
		return err
	})
}
