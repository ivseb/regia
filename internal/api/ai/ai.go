package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	aianthropic "regia/internal/ai/anthropic"
	"regia/internal/ai/gemini"
	"regia/internal/ai/mcpserver"
	"regia/internal/ai/ollama"
	aiopenai "regia/internal/ai/openai"
	"regia/internal/ai/openaicompat"
	"regia/internal/ai/queue"
	demandhttp "regia/internal/api/demand"
	reviewshttp "regia/internal/api/reviews"
	"regia/internal/api/shared"
	workhttp "regia/internal/api/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
)

// aiKinds sono i tipi di fornitore: Anthropic (anche via AWS Bedrock e
// Google Vertex per la regione UE), OpenAI, Gemini, Ollama e il compatibile OpenAI; il finto
// solo in sviluppo (regia serve --dev) e nei test, come i finti connettori, e solo se il binario
// è compilato con il tag devtools: devAIKind è valorizzata da ai_devtools.go.
func aiKinds(dev bool) []ai.Kind {
	kinds := []ai.Kind{aianthropic.Register(), aianthropic.RegisterBedrock(), aianthropic.RegisterVertex(),
		aiopenai.Register(), gemini.Register(), ollama.Register(), openaicompat.Register()}
	if dev && devAIKind != nil {
		kinds = append(kinds, devAIKind())
	}
	return kinds
}

// devAIKind crea il fornitore AI finto; resta nil nel binario di produzione.
var devAIKind func() ai.Kind

// AiInit riusa il servizio di intelligenza artificiale fornito o lo costruisce con gli strumenti e i servizi di dominio disponibili.
func (s *Server) AiInit(o shared.Options) {
	s.Assistant = o.AI
	if s.Assistant == nil && o.DB != nil {
		box := o.SecretBox
		if box == nil {
			box = secretbox.Random()
		}
		s.Assistant = ai.New(ai.Options{DB: o.DB, Box: box, Kinds: aiKinds(o.Dev), Dev: o.Dev, AllowPrivate: o.ConnectorAllowPrivate, Log: o.Log,
			Tools: s.AITools(), GRC: ai.GRCServices{GRC: s.GRC, Risk: s.Risk, KB: s.Knowledge}})
	}
}

func (s *Server) aiRoutes(mux *http.ServeMux) {
	const b = "/api/v1/ai"
	mux.HandleFunc("GET "+b+"/status", shared.InTenant(s.aiStatus))
	mux.HandleFunc("GET "+b+"/queue", shared.InTenant(s.aiQueue))
	mux.HandleFunc("GET "+b+"/settings", shared.AdminOnly(s.aiSettings))
	mux.HandleFunc("PUT "+b+"/settings", shared.AdminSession(s.aiSaveSettings))
	mux.HandleFunc("POST "+b+"/providers", shared.AdminSession(s.aiCreateProvider))
	mux.HandleFunc("PATCH "+b+"/providers/{id}", shared.AdminSession(s.aiUpdateProvider))
	mux.HandleFunc("DELETE "+b+"/providers/{id}", shared.AdminSession(s.aiDeleteProvider))
	mux.HandleFunc("GET "+b+"/providers/{id}/models", shared.AdminOnly(s.aiProviderModels))
	mux.HandleFunc("POST "+b+"/providers/{id}/test", shared.AdminSession(s.aiTestProvider))
	mux.HandleFunc("GET "+b+"/usage", shared.AdminOnly(s.aiUsage))
	mux.HandleFunc("GET "+b+"/yield", shared.AdminOnly(s.aiYield))
	mux.HandleFunc("GET "+b+"/conversations", shared.InTenant(s.aiConversations))
	mux.HandleFunc("GET "+b+"/conversations/{id}", shared.InTenant(s.aiConversation))
	mux.HandleFunc("DELETE "+b+"/conversations/{id}", shared.InTenant(s.aiDeleteConversation))
	mux.HandleFunc("POST "+b+"/ask", shared.InTenant(s.aiAsk))
	mux.HandleFunc("POST "+b+"/graph", shared.InTenant(s.aiGraph))
	// Assistente nella scheda.
	mux.HandleFunc("POST "+b+"/card", shared.InTenant(s.aiCard))
	mux.HandleFunc("POST "+b+"/card/insert", shared.InTenant(s.aiCardInsert))
	mux.HandleFunc("POST "+b+"/brief", shared.InTenant(s.aiBrief))
	mux.HandleFunc("POST "+b+"/ocr/{tenant}", shared.InTenant(s.aiOCR))
	mux.HandleFunc("GET "+b+"/ocr/{tenant}/{id}", shared.InTenant(s.aiOCR))
	mux.HandleFunc("DELETE "+b+"/ocr/{tenant}/{id}", shared.InTenant(s.aiOCR))
	mux.HandleFunc("POST "+b+"/card/triage", shared.InTenant(s.aiCardTriage))
	mux.HandleFunc("POST "+b+"/card/links", shared.InTenant(s.aiCardLinks))
	// Questionari precompilati.
	(&reviewshttp.Server{State: s.State}).ReviewsAIRoutes(mux)
	// Impatti proposti dalla richiesta e prova all'indietro.
	(&demandhttp.Server{State: s.State}).ImpactsAIRoutes(mux)
	// Story dall'epic con i criteri di accettazione.
	(&workhttp.Server{State: s.State}).StoriesAIRoutes(mux)
	// GRC assistito.
	mux.HandleFunc("POST "+b+"/grc/map", shared.InTenant(s.aiGRCMap))
	mux.HandleFunc("POST "+b+"/grc/map/decide", shared.InTenant(s.aiGRCDecide))
	mux.HandleFunc("POST "+b+"/grc/draft", shared.InTenant(s.aiGRCDraft))
	mux.HandleFunc("POST "+b+"/grc/draft/save", shared.InTenant(s.aiGRCDraftSave))
	mux.HandleFunc("POST "+b+"/grc/notice", shared.InTenant(s.aiGRCNotice))
	mux.HandleFunc("POST "+b+"/grc/notice/save", shared.InTenant(s.aiGRCNoticeSave))
	mux.HandleFunc("POST "+b+"/proposals/{id}/confirm", shared.InTenant(s.aiConfirm))
	mux.HandleFunc("POST "+b+"/proposals/{id}/reject", shared.InTenant(s.aiReject))
	// Server MCP: solo con un token API personale o un access token OAuth (oauth.go),
	// nel tenant del token.
	mux.Handle(shared.MCPPath, mcpserver.Handler(mcpserver.Options{AI: s.Assistant, DB: s.DB, Version: s.Version, BaseURL: s.Administration.BaseURL, Log: s.Log,
		Caller: func(r *http.Request) *mcpserver.Caller {
			p := shared.Principal(r.Context())
			if p == nil || p.TokenID == "" || p.TenantID == "" {
				return nil
			}
			return &mcpserver.Caller{TenantID: p.TenantID, Actor: shared.ActorOf(r, p), ReadOnly: p.ReadOnly()}
		},
		Changed: func(tenantID, _ string) {
			s.Events.Publish(tenantID, shared.Event{Kind: "changed", Path: shared.MCPPath, At: time.Now().UnixMilli()}, nil)
		},
		ModulesOff: s.ModulesOff,
		// Senza token valido il 401 indica i metadati OAuth della risorsa protetta (oauth.go).
		Challenge: func(r *http.Request) string { return s.McpChallenge(r, "") }}))
}

// aiStatus dice se l'assistente AI è usabile nell'organizzazione e per chi chiama.
// Restituisce anche se c'è un'analisi di richiesta in corso per la persona (`intake_running`), se la lettura OCR è disponibile (`ocr`) e se il riepilogo locale è attivo (`local_brief`).
func (s *Server) aiStatus(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		st, err := s.Assistant.StatusFor(r.Context(), tx)
		var running bool
		if err == nil && st.Enabled && st.SubmitAnalysis && p.MemberID != "" && p.TokenID == "" {
			running, err = ai.IntakeRunning(r.Context(), tx, p.MemberID)
		}
		return struct {
			ai.Status
			IntakeRunning bool `json:"intake_running,omitempty"`
			OCR           bool `json:"ocr,omitempty"`
			LocalBrief    bool `json:"local_brief,omitempty"`
		}{st, running, s.OCR != nil && s.OCR.Allowed(p), p.TokenID == "" && slices.Contains(s.LocalBriefTenants, p.TenantID)}, err
	})
}

// aiQueue dice se una richiesta di chi chiama sta aspettando il proprio turno sul modello della rete interna, e quante persone ha davanti.
func (s *Server) aiQueue(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out queue.Place
	if s.Assistant != nil {
		out = s.Assistant.QueueFor(p.TenantID, p.MemberID)
	}
	shared.Quiet(r)
	shared.WriteJSON(w, http.StatusOK, out)
}

// aiConversationBody è una conversazione con i suoi messaggi.
type aiConversationBody struct {
	Conversation *ai.Conversation `json:"conversation"`
	Messages     []ai.ChatMessage `json:"messages"`
}

type aiKindView struct {
	Key         string         `json:"key"`
	NeedsKey    bool           `json:"needs_key"`
	NeedsURL    bool           `json:"needs_url"`
	OptionalURL bool           `json:"optional_url"`
	DefaultURL  string         `json:"default_url"`
	Cloud       string         `json:"cloud"`
	External    bool           `json:"external"`
	Tools       bool           `json:"tools"`
	Proposed    []ai.ModelInfo `json:"proposed"`
}

// aiSettingsBody è la risposta delle impostazioni AI: le chiavi sono in ordine alfabetico come
// prima, quando la risposta era una mappa.
type aiSettingsBody struct {
	Budget    ai.Budget        `json:"budget"`
	Dev       bool             `json:"dev"`
	Features  []ai.Feature     `json:"features"`
	Kinds     []aiKindView     `json:"kinds"`
	Providers []ai.ProviderRow `json:"providers"`
	Settings  ai.Settings      `json:"settings"`
}

// aiItems è l'elenco racchiuso in «items».
type aiItems[T any] struct {
	Items []T `json:"items"`
}

func (s *Server) aiSettingsView(r *http.Request, tx pgx.Tx) (*aiSettingsBody, error) {
	st, err := ai.LoadSettings(r.Context(), tx)
	if err != nil {
		return nil, err
	}
	provs, err := s.Assistant.Providers(r.Context(), tx)
	if err != nil {
		return nil, err
	}
	bud, err := s.Assistant.Budget(r.Context(), tx)
	if err != nil {
		return nil, err
	}
	kinds := []aiKindView{}
	for _, k := range s.Assistant.Kinds() {
		prop := k.Proposed
		if prop == nil {
			prop = []ai.ModelInfo{}
		}
		kinds = append(kinds, aiKindView{Key: k.Key, NeedsKey: k.NeedsKey, NeedsURL: k.NeedsURL, OptionalURL: k.OptionalURL,
			DefaultURL: k.DefaultURL, Cloud: k.Cloud, External: k.External, Tools: k.Tools, Proposed: prop})
	}
	return &aiSettingsBody{Settings: st, Providers: provs, Kinds: kinds, Features: ai.Features, Budget: bud, Dev: s.Dev}, nil
}

// aiSettings restituisce le impostazioni dell'assistente AI: funzioni, fornitori, tipi di fornitore disponibili e budget. Solo per l'amministratore dell'organizzazione.
func (s *Server) aiSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) { return s.aiSettingsView(r, tx) })
}

// aiSaveSettings salva le impostazioni dell'assistente AI e restituisce la vista aggiornata. Solo per l'amministratore dell'organizzazione, con sessione.
func (s *Server) aiSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.SettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.AiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if _, err := s.Assistant.SaveSettings(r.Context(), tx, shared.ActorOf(r, p), in); err != nil {
			return nil, err
		}
		return s.aiSettingsView(r, tx)
	})
}

// aiCreateProvider aggiunge un fornitore di modelli AI all'organizzazione. Solo per l'amministratore dell'organizzazione, con sessione.
func (s *Server) aiCreateProvider(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.ProviderInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.AiTx(w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.Assistant.CreateProvider(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// aiUpdateProvider modifica un fornitore di modelli AI. Solo per l'amministratore dell'organizzazione, con sessione.
func (s *Server) aiUpdateProvider(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.ProviderInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.AiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.Assistant.UpdateProvider(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// aiDeleteProvider elimina un fornitore di modelli AI. Solo per l'amministratore dell'organizzazione, con sessione.
func (s *Server) aiDeleteProvider(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.AiTx(w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Assistant.DeleteProvider(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// aiProviderModels elenca i modelli offerti da un fornitore AI configurato. Solo per l'amministratore dell'organizzazione.
func (s *Server) aiProviderModels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	list, err := s.Assistant.ProviderModels(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	if list == nil {
		list = []ai.ModelInfo{}
	}
	shared.WriteJSON(w, http.StatusOK, aiItems[ai.ModelInfo]{Items: list})
}

// aiTestProvider prova la connessione del fornitore (modelli, credenziali, modelli senza strumenti).
func (s *Server) aiTestProvider(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Model string `json:"model"`
	}
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	result, err := s.Assistant.TestProvider(r.Context(), p.TenantID, shared.ActorOf(r, p), r.PathValue("id"), in.Model)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, result)
}

// aiUsage restituisce il consumo dell'assistente AI del mese indicato in `month`. Solo per l'amministratore dell'organizzazione.
func (s *Server) aiUsage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.Assistant.Usage(r.Context(), tx, r.URL.Query().Get("month"))
	})
}

// aiYield è la resa delle proposte per funzione (?days=30|90|365), con gli stessi permessi del consumo.
func (s *Server) aiYield(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	days := 0
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			n = -1
		}
		days = n
	}
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.Assistant.Yield(r.Context(), tx, days)
	})
}

// aiConversations elenca le conversazioni con l'assistente AI di chi chiama.
func (s *Server) aiConversations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		list, err := s.Assistant.Conversations(r.Context(), tx, shared.ActorOf(r, p))
		return aiItems[ai.Conversation]{Items: list}, err
	})
}

// aiConversation restituisce una conversazione con l'assistente AI e i suoi messaggi.
func (s *Server) aiConversation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		c, msgs, err := s.Assistant.Messages(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return aiConversationBody{Conversation: c, Messages: msgs}, err
	})
}

// aiDeleteConversation elimina una conversazione con l'assistente AI.
func (s *Server) aiDeleteConversation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.AiTx(w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Assistant.DeleteConversation(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// aiAsk pone una domanda all'assistente AI e restituisce la risposta, con le eventuali proposte di modifica da confermare.
// Con `Accept: text/event-stream` la risposta arriva in streaming.
func (s *Server) aiAsk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.AskInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	in.Session = p.MemberID != "" && p.TokenID == "" && p.AuthMethod != "oauth" && p.MemberType == "standard"
	lang := s.MemberLang(r, p)
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		s.aiAskStream(w, r, p, lang, in)
		return
	}
	res, err := s.Assistant.Ask(r.Context(), p.TenantID, shared.ActorOf(r, p), lang, in)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// aiAskStream risponde in streaming (Server-Sent Events): eventi «text», «tool» e «step»
// mentre l'assistente lavora, poi «done» con lo stesso corpo della risposta JSON, oppure
// «error» con il problema (stesso formato degli errori dell'API).
func (s *Server) aiAskStream(w http.ResponseWriter, r *http.Request, p *auth.Principal, lang string, in ai.AskInput) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // una risposta lunga dura più del WriteTimeout del server
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	var mu sync.Mutex
	send := func(event string, v any) {
		b, _ := json.Marshal(v)
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		_ = rc.Flush()
	}
	send("start", struct{}{})
	res, err := s.Assistant.AskStream(r.Context(), p.TenantID, shared.ActorOf(r, p), lang, in, func(ev ai.AskEvent) { send(ev.Type, ev) })
	if err != nil {
		rec := httptest.NewRecorder()
		s.AiError(rec, r, err)
		var problem map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &problem)
		if problem == nil {
			problem = map[string]any{"status": rec.Code}
		}
		send("error", problem)
		return
	}
	send("done", res)
}

// aiGraph traduce una domanda sul grafo in una query (funzione «graph_questions»).
func (s *Server) aiGraph(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.GraphInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.Assistant.GraphQuestion(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), in)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// aiCard: riassunto, cosa manca per decidere o bozza sulla scheda di un elemento.
func (s *Server) aiCard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.CardInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.Assistant.Card(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), in)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// aiCardInsert inserisce una bozza riletta dalla persona (commento o descrizione).
func (s *Server) aiCardInsert(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.InsertInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.Assistant.Insert(r.Context(), p.TenantID, shared.ActorOf(r, p), in)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// aiCardTriage: duplicati probabili e classificazione proposta per un elemento in creazione.
func (s *Server) aiCardTriage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.TriageInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.Assistant.Triage(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), in)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// aiCardLinks crea i collegamenti accettati alla creazione.
func (s *Server) aiCardLinks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.LinksInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.Assistant.Links(r.Context(), p.TenantID, shared.ActorOf(r, p), in)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, aiItems[ai.LinkOutcome]{Items: res})
}

func (s *Server) aiDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal, confirm bool) {
	res, err := s.Assistant.Decide(r.Context(), p.TenantID, shared.ActorOf(r, p), r.PathValue("id"), confirm)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// aiConfirm conferma una proposta dell'assistente AI e la applica con i permessi di chi chiama, ricontrollati in quel momento.
func (s *Server) aiConfirm(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.aiDecide(w, r, p, true)
}

// aiReject rifiuta una proposta dell'assistente AI senza applicarla.
func (s *Server) aiReject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.aiDecide(w, r, p, false)
}

// aiBrief propone titolo, requisiti, domande aperte e impatti sulle applicazioni a partire dagli estratti ricevuti.
// Serve `portal.submit` o `element.write` (più `element.read` se ci sono applicazioni o un progetto); l'organizzazione deve essere quella del corpo, altrimenti risponde «vietato». Con `Accept: text/event-stream` risponde in streaming; oltre il tempo massimo risponde 504.
func (s *Server) aiBrief(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ai.BriefInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	off, err := s.ModulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	if in.Tenant != p.TenantID || !(p.Can("element.write") || p.Can("portal.submit")) ||
		off["demand"] || (in.Project && (off["projects"] || !p.Can("element.read") || !p.Can("element.write"))) ||
		(len(in.Apps) > 0 && (off["architecture"] || !p.Can("element.read") || !p.Can("element.write"))) {
		s.AiError(w, r, ai.ErrForbidden)
		return
	}
	shared.Quiet(r)
	actor := shared.ActorOf(r, p)
	limit := s.Assistant.TimeFor(r.Context(), p.TenantID, briefTimeout)
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		s.streamBrief(w, r, limit, briefPulse, func(ctx context.Context, progress func(string)) (any, error) {
			return s.Assistant.BriefProgress(ctx, p.TenantID, actor, in, progress)
		})
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(limit + 10*time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), limit)
	defer cancel()
	res, err := s.Assistant.Brief(ctx, p.TenantID, actor, in)
	if ctx.Err() == context.DeadlineExceeded {
		shared.WriteProblem(w, r, http.StatusGatewayTimeout, "ai.brief_timeout", "Tempo massimo di generazione superato.")
		return
	}
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}
