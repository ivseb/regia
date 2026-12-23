package ai

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/ai/queue"
	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/httpwait"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/telemetry"
)

// Options configura il servizio.
type Options struct {
	DB  *db.DB
	Box *secretbox.Box
	// Kinds sono i tipi di fornitore registrati (Anthropic, compatibile OpenAI; il finto solo
	// in sviluppo e nei test).
	Kinds []Kind
	// Tools sono gli strumenti con i permessi della persona (internal/ai/tools).
	Tools *tools.Services
	// GRC: i moduli del GRC assistito, con i permessi della persona.
	GRC GRCServices
	// Dev toglie la protezione SSRF (http e indirizzi locali).
	Dev bool
	// AllowPrivate è il consenso dell'operatore alle reti interne (REGIA_CONNECTOR_ALLOW_PRIVATE).
	AllowPrivate bool
	Log          *slog.Logger
	// Timeout di una chiamata al modello (default 3 minuti).
	Timeout time.Duration
	Now     func() time.Time
}

// Service è il livello AI di tutti i tenant.
type Service struct {
	o     Options
	kinds map[string]Kind
	order []string
	// lines sono le code dei fornitori della rete interna, per indirizzo.
	lines queue.Lines
}

// New crea il servizio.
func New(o Options) *Service {
	if o.Box == nil {
		o.Box = secretbox.Random()
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Timeout == 0 {
		o.Timeout = 3 * time.Minute
	}
	s := &Service{o: o, kinds: map[string]Kind{}}
	for _, k := range o.Kinds {
		if _, dup := s.kinds[k.Key]; !dup {
			s.order = append(s.order, k.Key)
		}
		s.kinds[k.Key] = k
	}
	return s
}

// Tools restituisce gli strumenti (gli stessi del server MCP).
func (s *Service) Tools() *tools.Services { return s.o.Tools }

// httpClient prepara il client con la politica di rete dei connettori.
func (s *Service) httpClient(p *ProviderRow) (*http.Client, error) {
	policy := ghapi.Public
	switch {
	case s.o.Dev:
		policy = ghapi.Any
	case p.Local && s.o.AllowPrivate:
		policy = ghapi.Private
	}
	client, err := ghapi.NewHTTPClient(policy, "", s.callTime(p))
	if err == nil {
		telemetry.Instrument(client, "ai")
	}
	return client, err
}

// Target è il modello scelto per una funzione: fornitore, modello, livello e capacità.
type Target struct {
	Feature  string
	Tier     string
	Provider *ProviderRow
	Kind     Kind
	Model    string
	// Tools: il modello sa chiamare strumenti (altrimenti solo riassunti e bozze).
	Tools bool
	// Mask: i dati personali vanno mascherati (fornitore esterno e mascheramento acceso).
	Mask bool
	// TierEffort e RouteEffort: il ragionamento configurato per il livello e per la funzione
	// (vuoto = automatico); CallStream sceglie con effortFor.
	TierEffort  string
	RouteEffort string
}

// Resolve sceglie il modello di una funzione: la funzione spostata su un modello preciso,
// altrimenti il suo livello (rapido senza modello = approfondito, e viceversa).
func (s *Service) Resolve(ctx context.Context, tx pgx.Tx, feature string) (*Target, Settings, error) {
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return nil, st, err
	}
	if !st.Enabled {
		return nil, st, ErrDisabled
	}
	f, ok := featureByKey(feature)
	if !ok {
		return nil, st, &Error{Status: 400, Code: "ai.feature_unknown", Msg: "funzione sconosciuta"}
	}
	t := &Target{Feature: feature, Tier: f.Tier}
	r := st.Routes[feature]
	if r.Disabled {
		return nil, st, ErrDisabled
	}
	t.RouteEffort = r.Reasoning
	choice, other := pickChoice(st, r, t)
	if choice.ProviderID == "" || choice.Model == "" {
		return nil, st, ErrNotConfigured
	}
	p, err := s.provider(ctx, tx, choice.ProviderID)
	if err != nil {
		return nil, st, ErrNotConfigured
	}
	// Una funzione che lavora con gli strumenti (l'assistente, la wiki) e che non è stata
	// spostata a mano: se il modello del suo livello non li sa usare e quello dell'altro sì,
	// usa l'altro livello invece di perdere gli strumenti.
	if f.NeedsTools && r.Tier == "" && !toolsFor(p, choice.Model) && other.ProviderID != "" && other.Model != "" {
		if op, err := s.provider(ctx, tx, other.ProviderID); err == nil && toolsFor(op, other.Model) {
			p, choice = op, other
			if t.Tier == TierFast {
				t.Tier = TierDeep
			} else {
				t.Tier = TierFast
			}
		}
	}
	if p.BillingPaused {
		return nil, st, ErrBilling
	}
	t.Provider, t.Model, t.TierEffort = p, choice.Model, choice.Reasoning
	t.Kind = s.kinds[p.Kind]
	t.Tools = toolsFor(p, choice.Model)
	t.Mask = st.MaskPersonalData && !p.Local
	return t, st, nil
}

// pickChoice sceglie il modello della funzione (deroga, livello proprio o l'altro livello se manca) e l'alternativa.
// Segna in t il livello usato.
func pickChoice(st Settings, r Route, t *Target) (choice, other TierChoice) {
	switch {
	case r.ProviderID != "":
		choice, t.Tier = TierChoice{ProviderID: r.ProviderID, Model: r.Model}, ""
	default:
		if r.Tier != "" {
			t.Tier = r.Tier
		}
		choice, other = st.Deep, st.Fast
		if t.Tier == TierFast {
			choice, other = st.Fast, st.Deep
		}
		if choice.ProviderID == "" {
			choice, other = other, TierChoice{}
		}
	}
	return choice, other
}

// CallMeta descrive la chiamata per il registro.
type CallMeta struct {
	TenantID       string
	Actor          engine.Actor
	ConversationID string
	ElementIDs     []string
}

// Call fa una chiamata al modello del target: controlla il budget prima e la registra in
// ai_calls dopo, qualunque sia l'esito. Il registro ha l'hash del prompt, non il contenuto.
func (s *Service) Call(ctx context.Context, t *Target, req Request, meta CallMeta) (*Response, error) {
	return s.CallStream(ctx, t, req, meta, nil)
}

// CallStream è Call con il testo restituito mentre arriva: onText riceve i pezzi in ordine.
// Con un adattatore che non sa farlo (Streamer), onText riceve tutto il testo alla fine.
func (s *Service) CallStream(ctx context.Context, t *Target, req Request, meta CallMeta, onText func(string)) (*Response, error) {
	req.Model = t.Model
	req.Deep = t.Tier != TierFast
	f, _ := featureByKey(t.Feature)
	req.Effort = effortFor(t.RouteEffort, t.TierEffort, f.DeepEffort, req.Deep, req.Brief)
	req.EffortChosen = t.RouteEffort != "" || t.TierEffort != ""
	req.MaxTokens = thinkingHeadroom(req.MaxTokens, req.Effort != EffortLow, t.Provider.Local)
	if !t.Tools {
		req.Tools = nil
	}
	hash := promptHash(req)
	rec := callRecord{Feature: t.Feature, Kind: t.Provider.Kind, Model: t.Model, Tier: t.Tier, PromptHash: hash,
		ElementIDs: meta.ElementIDs, ConversationID: meta.ConversationID, MemberID: meta.Actor.MemberID}
	// Budget: oltre il 100% la chiamata non parte (e resta nel registro come rifiutata).
	var bud Budget
	if err := s.o.DB.InTenant(ctx, meta.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		bud, err = s.budget(ctx, tx)
		return err
	}); err != nil {
		return nil, err
	}
	if bud.State == BudgetBlocked {
		rec.Outcome, rec.ErrorCode = "refused", "budget"
		s.record(ctx, meta.TenantID, rec)
		return nil, ErrBudget
	}
	prov, _, err := s.instance(t.Provider)
	if err != nil {
		rec.Outcome, rec.ErrorCode = "error", ErrorCode(err)
		s.record(ctx, meta.TenantID, rec)
		return nil, err
	}
	// Con un budget: i token dell'input si contano prima (API del fornitore o stima) e la
	// chiamata non parte se da sola porterebbe oltre il limite.
	// Prima la stima locale: il conteggio del fornitore è un giro in più a ogni chiamata (e a
	// ogni passo dell'assistente), quindi si chiede solo quando la stima, raddoppiata per
	// prudenza, arriva vicino al limite.
	if bud.State != BudgetNone {
		in := EstimateTokens(req)
		if over(bud, Cost(t.Provider, t.Model, 2*in, 0), 2*in) {
			in = s.countTokens(ctx, prov, req)
		}
		if over(bud, Cost(t.Provider, t.Model, in, 0), in) {
			rec.Outcome, rec.ErrorCode, rec.In = "refused", "budget", in
			s.record(ctx, meta.TenantID, rec)
			return nil, ErrBudgetCall
		}
	}
	resp, took, err := s.answer(ctx, t, prov, req, meta, onText)
	rec.Duration = took
	if err != nil {
		// Nel log il motivo dato dal fornitore (mai il prompt): il registro ha solo il codice.
		s.o.Log.Warn("chiamata al modello non riuscita", "feature", t.Feature, "provider", t.Provider.Kind,
			"model", t.Model, "code", ErrorCode(err), "error", clip.Runes(err.Error(), 500))
		rec.Outcome, rec.ErrorCode = "error", ErrorCode(err)
		var pe *ProviderError
		if errors.As(err, &pe) && pe.Status == http.StatusPaymentRequired {
			rec.BillingProvider, rec.ProviderUpdated, rec.ErrorCode = t.Provider.ID, t.Provider.configuredAt, "billing"
			err = ErrBilling
		}
		s.record(ctx, meta.TenantID, rec)
		return nil, err
	}
	rec.In, rec.Out, rec.CacheRead, rec.CacheWrite = resp.InputTokens, resp.OutputTokens, resp.CacheReadTokens, resp.CacheWriteTokens
	if resp.Model != "" {
		rec.Model = resp.Model
	}
	rec.Cost = CostCached(t.Provider, t.Model, resp.InputTokens, resp.CacheReadTokens, resp.CacheWriteTokens, resp.OutputTokens)
	rec.Outcome = "ok"
	if resp.Stop == StopRefusal {
		rec.Outcome, rec.ErrorCode = "refused", "model_refusal"
	}
	s.record(ctx, meta.TenantID, rec)
	s.warnBudget(ctx, meta)
	return resp, nil
}

// answer aspetta il proprio turno, se il fornitore ha una coda, e chiama il modello. Restituisce la durata della
// sola chiamata: anche il suo tempo massimo parte quando tocca a lei.
func (s *Service) answer(ctx context.Context, t *Target, prov Provider, req Request, meta CallMeta, onText func(string)) (*Response, time.Duration, error) {
	if t.Provider.Local {
		httpwait.Extend(ctx, localPatience+answerMargin)
		leave, err := s.lines.Enter(ctx, t.Provider.BaseURL, meta.TenantID, meta.Actor.MemberID)
		if err != nil {
			return nil, 0, err
		}
		defer leave()
	}
	limit := s.callTime(t.Provider)
	httpwait.Extend(ctx, limit+answerMargin)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	start := s.o.Now()
	if st, ok := prov.(Streamer); ok && onText != nil {
		resp, err := st.ChatStream(ctx, req, onText)
		return resp, s.o.Now().Sub(start), err
	}
	resp, err := prov.Chat(ctx, req)
	if err == nil && onText != nil && resp.Message.Text != "" {
		onText(resp.Message.Text)
	}
	return resp, s.o.Now().Sub(start), err
}

// countTokens conta i token dell'input: con l'API del fornitore se l'adattatore la offre
// (TokenCounter), altrimenti, o se il conteggio non riesce, con la stima.
func (s *Service) countTokens(ctx context.Context, prov Provider, req Request) int64 {
	if tc, ok := prov.(TokenCounter); ok {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		n, err := tc.CountTokens(cctx, req)
		if err == nil && n > 0 {
			return n
		}
		s.o.Log.Debug("conteggio dei token non riuscito, uso la stima", "error", err)
	}
	return EstimateTokens(req)
}

// over dice se una chiamata con quel costo e quei token d'input supererebbe il budget del mese.
func over(b Budget, cost float64, in int64) bool {
	if b.LimitUSD != nil && *b.LimitUSD > 0 && b.SpentUSD+cost > *b.LimitUSD {
		return true
	}
	return b.LimitTokens != nil && *b.LimitTokens > 0 && b.Tokens+in > *b.LimitTokens
}

// promptHash è lo SHA-256 della richiesta (modello, istruzioni, messaggi, nomi degli strumenti).
func promptHash(req Request) []byte {
	type shape struct {
		Model    string    `json:"model"`
		System   string    `json:"system"`
		Messages []Message `json:"messages"`
		Tools    []string  `json:"tools"`
	}
	sh := shape{Model: req.Model, System: req.System, Messages: req.Messages}
	for _, t := range req.Tools {
		sh.Tools = append(sh.Tools, t.Name)
	}
	b, _ := json.Marshal(sh)
	h := sha256.Sum256(b)
	return h[:]
}

type callRecord struct {
	MemberID, Feature, Kind, Model, Tier string
	BillingProvider                      string
	ProviderUpdated                      time.Time
	In, Out, CacheRead, CacheWrite       int64
	Cost                                 float64
	Outcome, ErrorCode                   string
	PromptHash                           []byte
	ElementIDs                           []string
	ConversationID                       string
	Duration                             time.Duration
}

// record scrive la riga del registro in una transazione sua: resta anche se il resto fallisce.
func (s *Service) record(ctx context.Context, tenantID string, r callRecord) {
	ids := r.ElementIDs
	if ids == nil {
		ids = []string{}
	}
	if len(ids) > 200 {
		ids = ids[:200]
	}
	err := s.o.DB.InTenant(context.WithoutCancel(ctx), tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := aisql.New(tx)
		if r.BillingProvider != "" {
			// Limita le richieste successive solo con la stessa configurazione.
			if err := q.PauseProviderBilling(ctx, aisql.PauseProviderBillingParams{ID: r.BillingProvider, UpdatedAt: r.ProviderUpdated}); err != nil {
				return err
			}
		}
		return q.RecordCall(ctx, callParams(r, ids))
	})
	if err != nil {
		s.o.Log.Warn("registro delle chiamate AI", "error", err, "feature", r.Feature, "outcome", r.Outcome)
	}
}

func callParams(r callRecord, ids []string) aisql.RecordCallParams {
	ms := r.Duration.Milliseconds()
	return aisql.RecordCallParams{
		MemberID: sqlval.OptionalString(r.MemberID), Feature: r.Feature, Provider: r.Kind, Model: r.Model, Tier: sqlval.OptionalString(r.Tier),
		InputTokens: &r.In, OutputTokens: &r.Out, CostUsd: r.Cost, ElementIds: ids, PromptSha256: r.PromptHash,
		Outcome: &r.Outcome, ErrorCode: sqlval.OptionalString(r.ErrorCode), DurationMs: &ms,
		ConversationID: sqlval.OptionalString(r.ConversationID), CacheReadTokens: r.CacheRead, CacheWriteTokens: r.CacheWrite,
	}
}

// warnBudget: al primo superamento dell'80% nel mese resta una voce nel registro di audit e
// chi amministra l'organizzazione riceve una notifica (l'avviso si vede anche in
// Configurazione → AI e nel pannello Assistente).
func (s *Service) warnBudget(ctx context.Context, meta CallMeta) {
	err := s.o.DB.InTenant(context.WithoutCancel(ctx), meta.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		b, err := s.budget(ctx, tx)
		if err != nil || b.State == BudgetOK || b.State == BudgetNone {
			return err
		}
		n, err := aisql.New(tx).MarkBudgetWarned(ctx, b.MonthStart)
		if err != nil || n == 0 {
			return err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "ai.budget.warning", EntityType: "ai_settings"},
			budgetWarning{Percent: int(b.Percent), Month: b.Month}); err != nil {
			return err
		}
		// Notifica (e email, se attive) a chi amministra l'organizzazione, una volta al mese.
		rows, err := tx.Query(ctx, notify.AdminsSQL)
		if err != nil {
			return err
		}
		admins, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		_, err = notify.EmitDirectPayload(ctx, tx, notify.KindAI, admins, budgetWarningNotice{Event: "budget_warning", Percent: int(b.Percent), Month: b.Month})
		return err
	})
	if err != nil {
		s.o.Log.Warn("avviso del budget AI", "error", err)
	}
}

// Status è ciò che serve all'interfaccia per mostrare (o no) l'assistente.
type Status struct {
	Billing map[string]bool `json:"billing_paused,omitempty"`
	Enabled bool            `json:"enabled"`
	Ready   bool            `json:"ready"`
	Tools   bool            `json:"tools"`
	Model   string          `json:"model,omitempty"`
	Masked  bool            `json:"masked"`
	Budget  Budget          `json:"budget"`
	// RetentionDays: per quanti giorni restano le conversazioni.
	RetentionDays int `json:"retention_days"`
	// Features: le funzioni della scheda pronte (AI accesa e modello del loro livello), per
	// mostrare solo i pulsanti che funzionano. Senza AI è vuoto e la scheda non cambia.
	Features map[string]bool `json:"features"`
	// Local: si usa un modello della rete interna, che può avere una coda.
	Local bool `json:"local"`
	// MCP: il server MCP è acceso; la scheda mostra anche le proposte scritte da un client MCP
	// (casi di test, story, impatti) quando le funzioni di Regia non sono pronte.
	MCP bool `json:"mcp"`
	// SubmitAnalysis: l'analisi all'invio delle richieste è accesa (con l'AI accesa): il form della
	// nuova richiesta lo dice, perché dopo il salvataggio arrivano le proposte nella scheda Analisi.
	SubmitAnalysis bool `json:"submit_analysis"`
}

// StatusFor dice se l'assistente è usabile nel tenant.
func (s *Service) StatusFor(ctx context.Context, tx pgx.Tx) (Status, error) {
	t, st, err := s.Resolve(ctx, tx, FeatureAssistant)
	out := Status{Enabled: st.Enabled, RetentionDays: st.RetentionDays, MCP: st.MCPEnabled, SubmitAnalysis: st.Enabled && st.SubmitAnalysis}
	var ae *Error
	if err != nil && !errors.As(err, &ae) {
		return out, err
	}
	if t != nil {
		out.Ready, out.Tools, out.Model, out.Masked = true, t.Tools, t.Model, t.Mask
	}
	out.Features = map[string]bool{}
	out.Billing = map[string]bool{}
	if errors.Is(err, ErrBilling) {
		out.Billing[FeatureAssistant] = true
	}
	if st.Enabled {
		if out.Local, err = s.usesLocal(ctx, tx, st); err != nil {
			return out, err
		}
		for _, f := range append(CardFeatures[:len(CardFeatures):len(CardFeatures)], FeatureWiki, FeatureGRC, FeatureQuestionnaire, FeatureTestCases, FeatureRegression, FeatureImpacts, FeatureStories, FeaturePlan) {
			if ft, _, ferr := s.Resolve(ctx, tx, f); ferr == nil && ft != nil && (f != FeatureWiki || ft.Tools) {
				out.Features[f] = true
			} else if errors.Is(ferr, ErrBilling) {
				out.Billing[f] = true
			} else if ferr != nil && !errors.As(ferr, &ae) {
				return out, ferr
			}
		}
	}
	if out.Budget, err = s.budget(ctx, tx); err != nil {
		return out, err
	}
	return out, nil
}
