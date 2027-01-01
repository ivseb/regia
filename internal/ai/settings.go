package ai

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Livelli: le funzioni nominano un livello, non un modello.
const (
	TierFast = "fast"
	TierDeep = "deep"
)

// Funzioni dell'assistente e delle domande sul grafo (le altre stanno accanto al loro codice).
const (
	FeatureAssistant      = "assistant"
	FeatureGraphQuestions = "graph_questions"
)

// Feature è una funzione dell'AI con il suo livello predefinito. Active: già costruita
// (le altre si possono già spostare di livello o di modello, per quando arriveranno).
type Feature struct {
	Key        string `json:"key"`
	Tier       string `json:"tier"`
	NeedsTools bool   `json:"needs_tools"`
	Active     bool   `json:"active"`
	// DeepEffort: il ragionamento automatico al livello approfondito, se non è «alto».
	DeepEffort string `json:"-"`
	// CanSwitchOff: si può spegnere da sola, lasciando acceso il resto dell'AI.
	CanSwitchOff bool `json:"can_switch_off"`
}

// Features sono le funzioni dell'AI.
var Features = []Feature{
	// L'assistente fa più giri con gli strumenti e quasi ogni giro sceglie solo uno strumento:
	// conta la latenza di ogni chiamata, quindi di default usa il livello rapido (con Gemini 4
	// carbon ogni giro durava 8-9 secondi anche con 60 token di uscita). Spostato
	// sull'approfondito, in automatico ragiona a medio: ad alto ogni giro durerebbe molto di più.
	{Key: FeatureAssistant, Tier: TierFast, NeedsTools: true, Active: true, DeepEffort: EffortMedium},
	// Domande sul grafo: il modello scrive una query, Regia la prova; non chiama
	// strumenti. Tradurre in una query è un compito breve: di default il livello rapido.
	{Key: FeatureGraphQuestions, Tier: TierFast, Active: true},
	// Assistente nella scheda: riassunto, cosa manca per decidere, bozze; duplicati e
	// classificazione alla creazione. Il modello non chiama strumenti: Regia gli dà il contesto.
	{Key: FeatureSummary, Tier: TierFast, Active: true},
	{Key: FeatureGaps, Tier: TierDeep, Active: true},
	{Key: FeatureDrafts, Tier: TierDeep, Active: true, CanSwitchOff: true},
	{Key: FeatureTriage, Tier: TierFast, Active: true},
	// Wiki personale: aggiornamento in background con gli strumenti di lettura.
	{Key: FeatureWiki, Tier: TierFast, NeedsTools: true, Active: true},
	// GRC assistito: collegamenti evidenza → controllo, bozze di policy e runbook (con
	// gli strumenti di lettura se il modello li sa usare), bozza della notifica DORA.
	{Key: FeatureGRC, Tier: TierDeep, NeedsTools: true, Active: true},
	// Questionari precompilati: per le domande di una sezione, risposte proposte con la fonte
	// (risposte confermate, fatti del grafo, pagine, allegati). Non chiama strumenti.
	{Key: FeatureQuestionnaire, Tier: TierDeep, Active: true},
	// Casi di test dalla story: fino a sei casi proposti da story, criteri, requisiti e bug
	// collegati e casi esistenti. Non chiama strumenti.
	{Key: FeatureTestCases, Tier: TierDeep, Active: true},
	// Regressione per rischio: ordina e spiega in una riga i casi candidati che Regia ha già
	// calcolato. Facoltativa: senza, la proposta c'è lo stesso. Non chiama strumenti.
	{Key: FeatureRegression, Tier: TierFast, Active: true},
	// Impatti proposti dalla richiesta: fino a otto applicazioni da testo, asset citati, catalogo
	// con le capability e impatti di richieste simili. Non chiama strumenti.
	{Key: FeatureImpacts, Tier: TierDeep, Active: true},
	// Story dall'epic: fino a dieci story con criteri di accettazione da epic, origine (impatto e
	// richiesta o work package e progetto), applicazioni e story esistenti. Non chiama strumenti.
	{Key: FeatureStories, Tier: TierDeep, Active: true},
	{Key: FeaturePlan, Tier: TierDeep, Active: true, DeepEffort: EffortMedium, CanSwitchOff: true},
	// Discovery: punti e piste da ogni fonte, letta una volta sola; domande sul materiale, riscrittura
	// di un argomento e preparazione degli incontri. Non chiamano strumenti.
	{Key: FeatureDiscoveryRead, Tier: TierDeep, Active: true, DeepEffort: EffortMedium, CanSwitchOff: true},
	{Key: FeatureDiscovery, Tier: TierDeep, Active: true, DeepEffort: EffortMedium, CanSwitchOff: true},
	{Key: FeatureDiscoveryCode, Tier: TierDeep, NeedsTools: true, Active: true, DeepEffort: EffortMedium, CanSwitchOff: true},
}

func featureByKey(key string) (Feature, bool) {
	for _, f := range Features {
		if f.Key == key {
			return f, true
		}
	}
	return Feature{}, false
}

// Errori del dominio (l'API li traduce con il codice).
var (
	ErrBilling       = &Error{Status: 409, Code: "ai.provider_billing", Msg: "Il fornitore AI richiede una verifica del credito o della fatturazione. Rivolgiti all’amministratore."}
	ErrDisabled      = &Error{Status: 409, Code: "ai.disabled", Msg: "l'AI non è attiva in questa organizzazione"}
	ErrNotConfigured = &Error{Status: 409, Code: "ai.not_configured", Msg: "manca il modello del livello: l'amministratore deve completare le impostazioni dell'AI"}
	ErrBudget        = &Error{Status: 429, Code: "ai.budget_exhausted", Msg: "il budget mensile dell'AI è esaurito: le funzioni senza AI restano disponibili"}
	// ErrBudgetCall: il budget non è ancora esaurito, ma questa chiamata (token contati prima) lo supererebbe.
	ErrBudgetCall = &Error{Status: 429, Code: "ai.budget_insufficient", Msg: "il budget mensile dell'AI non basta per questa richiesta: prova con meno testo o aspetta il mese prossimo; le funzioni senza AI restano disponibili"}
	ErrNotFound   = &Error{Status: 404, Code: "ai.not_found", Msg: "non trovato"}
	ErrForbidden  = &Error{Status: 403, Code: "ai.forbidden", Msg: "operazione non consentita"}
)

// Error è un errore da mostrare così com'è, con il campo per i moduli.
type Error struct {
	Status int
	Code   string
	Field  string
	Msg    string
	// Params: parametri di traduzione del messaggio, di forma libera.
	Params map[string]any
}

// Error restituisce il messaggio già pronto per l'utente; il codice e il campo viaggiano a parte, per la traduzione lato API.
func (e *Error) Error() string { return e.Msg }

func invalid(field, code, msg string) error {
	return &Error{Status: 422, Code: code, Field: field, Msg: msg}
}

// TierChoice è il modello di un livello.
type TierChoice struct {
	ProviderID string `json:"provider_id"`
	Model      string `json:"model"`
	// Reasoning: il ragionamento del livello (low, medium, high; vuoto = automatico).
	Reasoning string `json:"reasoning,omitempty"`
}

// Route sposta una funzione su un altro livello o su un modello preciso (anche di un altro fornitore).
type Route struct {
	Disabled   bool   `json:"disabled,omitempty"`
	Tier       string `json:"tier,omitempty"`
	ProviderID string `json:"provider_id,omitempty"`
	Model      string `json:"model,omitempty"`
	// Reasoning: il ragionamento della funzione, che vince su quello del livello (vuoto = automatico).
	Reasoning string `json:"reasoning,omitempty"`
}

// Settings sono le impostazioni AI del tenant.
type Settings struct {
	Enabled            bool             `json:"enabled"`
	MaskPersonalData   bool             `json:"mask_personal_data"`
	MonthlyBudgetUSD   *float64         `json:"monthly_budget_usd"`
	MonthlyTokenBudget *int64           `json:"monthly_token_budget"`
	RetentionDays      int              `json:"retention_days"`
	Fast               TierChoice       `json:"fast"`
	Deep               TierChoice       `json:"deep"`
	Routes             map[string]Route `json:"routes"`
	// MCPEnabled: il server MCP è acceso (interruttore suo, indipendente da Enabled: il modello
	// è quello della persona e Regia non chiama nessun fornitore).
	MCPEnabled bool `json:"mcp_enabled"`
	// SubmitAnalysis: l'analisi all'invio delle richieste è accesa (categoria di rischio e impatti
	// proposti in background a ogni richiesta inviata; spenta finché chi amministra non la accende).
	SubmitAnalysis bool `json:"submit_analysis"`
	// Saved: le impostazioni sono già state salvate una volta (altrimenti sono i valori di partenza).
	Saved bool `json:"saved"`
	// Regulated: il tenant ha normative attive (DORA, NIS2...): il mascheramento parte acceso.
	Regulated bool `json:"regulated"`
}

// ProviderRow è un fornitore del tenant, senza la chiave.
type ProviderRow struct {
	configuredAt  time.Time
	BillingPaused bool     `json:"billing_paused,omitempty"`
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	Name          string   `json:"name"`
	BaseURL       string   `json:"base_url"`
	HasKey        bool     `json:"has_key"`
	NoToolsModels []string `json:"no_tools_models"`
	PriceInput    *float64 `json:"price_input_usd"`
	PriceOutput   *float64 `json:"price_output_usd"`
	// Local: indirizzo su questa macchina o sulla rete interna: i dati non escono (niente mascheramento).
	Local bool `json:"local"`
	// Region e ProjectID: regione e progetto del cloud (Bedrock, Vertex). Non sono segreti.
	Region    string `json:"region"`
	ProjectID string `json:"project_id"`
	// UsedBy: i livelli e le funzioni che lo usano; finché ce n'è uno non si toglie.
	UsedBy []string `json:"used_by"`
	secret []byte
}

// regulated: il tenant ha almeno una normativa (regolamento o direttiva) attiva.
func regulated(ctx context.Context, tx pgx.Tx) (bool, error) {
	return aisql.New(tx).HasActiveRegulation(ctx)
}

// LoadSettings legge le impostazioni; senza riga, i valori di partenza (spenta, 90 giorni,
// mascheramento acceso solo se il tenant è regolamentato).
func LoadSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	reg, err := regulated(ctx, tx)
	if err != nil {
		return Settings{}, err
	}
	st := Settings{RetentionDays: 90, Routes: map[string]Route{}, Regulated: reg, MaskPersonalData: reg}
	row, err := aisql.New(tx).LoadAISettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return Settings{}, err
	}
	st.Saved = true
	st.Enabled, st.MaskPersonalData, st.MonthlyBudgetUSD, st.MonthlyTokenBudget = row.Enabled, row.MaskPersonalData, row.MonthlyBudgetUsd, row.MonthlyTokenBudget
	st.RetentionDays, st.MCPEnabled, st.SubmitAnalysis = int(row.RetentionDays), row.McpEnabled, row.SubmitAnalysis
	st.Fast = TierChoice{ProviderID: sqlval.Deref(row.FastProviderID), Model: sqlval.Deref(row.FastModel), Reasoning: row.FastReasoning}
	st.Deep = TierChoice{ProviderID: sqlval.Deref(row.DeepProviderID), Model: sqlval.Deref(row.DeepModel), Reasoning: row.DeepReasoning}
	if len(row.Routes) > 0 {
		if err := json.Unmarshal(row.Routes, &st.Routes); err != nil {
			return Settings{}, err
		}
	}
	if st.Routes == nil {
		st.Routes = map[string]Route{}
	}
	return st, nil
}

// SettingsInput è il salvataggio delle impostazioni (sostituisce tutto).
type SettingsInput struct {
	Enabled            bool             `json:"enabled"`
	MaskPersonalData   bool             `json:"mask_personal_data"`
	MonthlyBudgetUSD   *float64         `json:"monthly_budget_usd"`
	MonthlyTokenBudget *int64           `json:"monthly_token_budget"`
	RetentionDays      int              `json:"retention_days"`
	Fast               TierChoice       `json:"fast"`
	Deep               TierChoice       `json:"deep"`
	Routes             map[string]Route `json:"routes"`
	MCPEnabled         bool             `json:"mcp_enabled"`
	SubmitAnalysis     bool             `json:"submit_analysis"`
}

// SaveSettings valida e salva le impostazioni (solo l'amministratore del tenant, controllato dall'API).
func (s *Service) SaveSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SettingsInput) (Settings, error) {
	provs, err := s.listProviders(ctx, tx)
	if err != nil {
		return Settings{}, err
	}
	has := func(id string) bool {
		return slices.ContainsFunc(provs, func(p ProviderRow) bool { return p.ID == id })
	}
	if err := checkSettingsTiers(&in, has); err != nil {
		return Settings{}, err
	}
	if err := checkSettingsLimits(&in); err != nil {
		return Settings{}, err
	}
	routes, err := cleanRoutes(in.Routes, has)
	if err != nil {
		return Settings{}, err
	}
	rj, _ := json.Marshal(routes)
	if err := aisql.New(tx).SaveAISettings(ctx, aisql.SaveAISettingsParams{
		Enabled: in.Enabled, MaskPersonalData: in.MaskPersonalData, MonthlyBudgetUsd: in.MonthlyBudgetUSD, MonthlyTokenBudget: in.MonthlyTokenBudget,
		RetentionDays: int32(in.RetentionDays), FastProviderID: sqlval.OptionalString(in.Fast.ProviderID), FastModel: sqlval.OptionalString(in.Fast.Model),
		DeepProviderID: sqlval.OptionalString(in.Deep.ProviderID), DeepModel: sqlval.OptionalString(in.Deep.Model), Routes: rj, McpEnabled: in.MCPEnabled,
		FastReasoning: in.Fast.Reasoning, DeepReasoning: in.Deep.Reasoning, SubmitAnalysis: in.SubmitAnalysis}); err != nil {
		return Settings{}, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "ai.settings.update", EntityType: "ai_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		settingsAudit{Enabled: in.Enabled, MaskPersonalData: in.MaskPersonalData, RetentionDays: in.RetentionDays,
			FastModel: in.Fast.Model, DeepModel: in.Deep.Model, FastReasoning: in.Fast.Reasoning, DeepReasoning: in.Deep.Reasoning,
			Routes: len(routes), MCPEnabled: in.MCPEnabled, SubmitAnalysis: in.SubmitAnalysis,
			MonthlyBudgetUSD: in.MonthlyBudgetUSD, MonthlyTokenBudget: in.MonthlyTokenBudget}); err != nil {
		return Settings{}, err
	}
	return LoadSettings(ctx, tx)
}

// checkSettingsTiers pulisce e verifica i due livelli (approfondito e rapido) e che l'AI accesa abbia un modello.
func checkSettingsTiers(in *SettingsInput, has func(string) bool) error {
	checkTier := func(field string, c *TierChoice) error {
		c.ProviderID, c.Model, c.Reasoning = strings.TrimSpace(c.ProviderID), strings.TrimSpace(c.Model), strings.TrimSpace(c.Reasoning)
		if !ValidEffort(c.Reasoning) {
			return invalid(field, "ai.reasoning_invalid", "ragionamento sconosciuto: automatico, basso, medio o alto")
		}
		switch {
		case c.ProviderID == "" && c.Model == "":
			return nil
		case c.ProviderID == "" || !has(c.ProviderID):
			return invalid(field, "ai.provider_unknown", "scegli un fornitore tra quelli configurati")
		case c.Model == "" || utf8.RuneCountInString(c.Model) > 200:
			return invalid(field, "ai.model_required", "scegli il modello del livello")
		}
		return nil
	}
	if err := checkTier("deep", &in.Deep); err != nil {
		return err
	}
	if err := checkTier("fast", &in.Fast); err != nil {
		return err
	}
	if in.Enabled && in.Deep.ProviderID == "" && in.Fast.ProviderID == "" {
		return invalid("deep", "ai.enable_needs_model", "per accendere l'AI serve almeno il modello di un livello")
	}
	return nil
}

// checkSettingsLimits verifica conservazione e budget (zero giorni vale il valore di default, 90).
func checkSettingsLimits(in *SettingsInput) error {
	if in.RetentionDays == 0 {
		in.RetentionDays = 90
	}
	if in.RetentionDays < 1 || in.RetentionDays > 3650 {
		return invalid("retention_days", "ai.retention_range", "la conservazione va da 1 a 3650 giorni")
	}
	if in.MonthlyBudgetUSD != nil && (*in.MonthlyBudgetUSD <= 0 || *in.MonthlyBudgetUSD > 1e9) {
		return invalid("monthly_budget_usd", "ai.budget_range", "il budget va lasciato vuoto o maggiore di zero")
	}
	if in.MonthlyTokenBudget != nil && *in.MonthlyTokenBudget <= 0 {
		return invalid("monthly_token_budget", "ai.budget_range", "il budget va lasciato vuoto o maggiore di zero")
	}
	return nil
}

// cleanRoutes verifica le deroghe per funzione e tiene solo quelle che cambiano qualcosa.
func cleanRoutes(in map[string]Route, has func(string) bool) (map[string]Route, error) {
	routes := map[string]Route{}
	for key, r := range in {
		f, ok := featureByKey(key)
		if !ok {
			return nil, invalid("routes", "ai.feature_unknown", "funzione sconosciuta: "+key)
		}
		r.Tier, r.ProviderID, r.Model, r.Reasoning = strings.TrimSpace(r.Tier), strings.TrimSpace(r.ProviderID), strings.TrimSpace(r.Model), strings.TrimSpace(r.Reasoning)
		if !ValidEffort(r.Reasoning) {
			return nil, invalid("routes", "ai.reasoning_invalid", "ragionamento sconosciuto per la funzione "+key)
		}
		switch {
		case f.CanSwitchOff && r.Disabled:
			routes[key] = Route{Disabled: true}
		case r.ProviderID != "":
			if !has(r.ProviderID) || r.Model == "" || utf8.RuneCountInString(r.Model) > 200 {
				return nil, invalid("routes", "ai.route_invalid", "per la funzione "+key+" scegli fornitore e modello")
			}
			routes[key] = Route{ProviderID: r.ProviderID, Model: r.Model, Reasoning: r.Reasoning}
		case r.Tier != "" && r.Tier != TierFast && r.Tier != TierDeep:
			return nil, invalid("routes", "ai.route_invalid", "livello sconosciuto per la funzione "+key)
		case r.Tier != "" && r.Tier != f.Tier:
			routes[key] = Route{Tier: r.Tier, Reasoning: r.Reasoning}
		case r.Reasoning != "":
			routes[key] = Route{Reasoning: r.Reasoning}
		}
	}
	return routes, nil
}

// Funzioni dell'AI nella Discovery: la lettura del materiale, il lavoro sul testo (domande, riscrittura,
// preparazione degli incontri) e la ricerca nel codice.
const (
	FeatureDiscoveryRead = "discovery_read"
	FeatureDiscovery     = "discovery"
	FeatureDiscoveryCode = "discovery_code"
)
