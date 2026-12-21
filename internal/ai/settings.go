package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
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
	{Key: FeatureDrafts, Tier: TierDeep, Active: true},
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
	{Key: FeaturePlan, Tier: TierDeep, Active: true, DeepEffort: EffortMedium},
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
	Params map[string]any
}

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
	secret    []byte
}

// regulated: il tenant ha almeno una normativa (regolamento o direttiva) attiva.
func regulated(ctx context.Context, tx pgx.Tx) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from tenant_frameworks tf
		join framework_versions v on v.id = tf.framework_version_id
		join frameworks f on f.id = v.framework_id
		where tf.tenant_id = app_tenant() and tf.status = 'active' and f.kind in ('regulation','directive'))`).Scan(&ok)
	return ok, err
}

// LoadSettings legge le impostazioni; senza riga, i valori di partenza (spenta, 90 giorni,
// mascheramento acceso solo se il tenant è regolamentato).
func LoadSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	reg, err := regulated(ctx, tx)
	if err != nil {
		return Settings{}, err
	}
	st := Settings{RetentionDays: 90, Routes: map[string]Route{}, Regulated: reg, MaskPersonalData: reg}
	var fastP, deepP, fastM, deepM *string
	var fastR, deepR string
	var routes []byte
	err = tx.QueryRow(ctx, `select enabled, mask_personal_data, monthly_budget_usd::float8, monthly_token_budget, retention_days,
		fast_provider_id::text, fast_model, deep_provider_id::text, deep_model, routes, mcp_enabled, fast_reasoning, deep_reasoning,
		submit_analysis
		from ai_settings where tenant_id = app_tenant()`).Scan(&st.Enabled, &st.MaskPersonalData, &st.MonthlyBudgetUSD, &st.MonthlyTokenBudget,
		&st.RetentionDays, &fastP, &fastM, &deepP, &deepM, &routes, &st.MCPEnabled, &fastR, &deepR, &st.SubmitAnalysis)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return Settings{}, err
	}
	st.Saved = true
	st.Fast = TierChoice{ProviderID: sqlval.Deref(fastP), Model: sqlval.Deref(fastM), Reasoning: fastR}
	st.Deep = TierChoice{ProviderID: sqlval.Deref(deepP), Model: sqlval.Deref(deepM), Reasoning: deepR}
	if len(routes) > 0 {
		if err := json.Unmarshal(routes, &st.Routes); err != nil {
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
		return Settings{}, err
	}
	if err := checkTier("fast", &in.Fast); err != nil {
		return Settings{}, err
	}
	if in.Enabled && in.Deep.ProviderID == "" && in.Fast.ProviderID == "" {
		return Settings{}, invalid("deep", "ai.enable_needs_model", "per accendere l'AI serve almeno il modello di un livello")
	}
	if in.RetentionDays == 0 {
		in.RetentionDays = 90
	}
	if in.RetentionDays < 1 || in.RetentionDays > 3650 {
		return Settings{}, invalid("retention_days", "ai.retention_range", "la conservazione va da 1 a 3650 giorni")
	}
	if in.MonthlyBudgetUSD != nil && (*in.MonthlyBudgetUSD <= 0 || *in.MonthlyBudgetUSD > 1e9) {
		return Settings{}, invalid("monthly_budget_usd", "ai.budget_range", "il budget va lasciato vuoto o maggiore di zero")
	}
	if in.MonthlyTokenBudget != nil && *in.MonthlyTokenBudget <= 0 {
		return Settings{}, invalid("monthly_token_budget", "ai.budget_range", "il budget va lasciato vuoto o maggiore di zero")
	}
	routes := map[string]Route{}
	for key, r := range in.Routes {
		if _, ok := featureByKey(key); !ok {
			return Settings{}, invalid("routes", "ai.feature_unknown", "funzione sconosciuta: "+key)
		}
		r.Tier, r.ProviderID, r.Model, r.Reasoning = strings.TrimSpace(r.Tier), strings.TrimSpace(r.ProviderID), strings.TrimSpace(r.Model), strings.TrimSpace(r.Reasoning)
		if !ValidEffort(r.Reasoning) {
			return Settings{}, invalid("routes", "ai.reasoning_invalid", "ragionamento sconosciuto per la funzione "+key)
		}
		switch {
		case (key == FeaturePlan || key == FeatureDrafts) && r.Disabled:
			routes[key] = Route{Disabled: true}
		case r.ProviderID != "":
			if !has(r.ProviderID) || r.Model == "" || utf8.RuneCountInString(r.Model) > 200 {
				return Settings{}, invalid("routes", "ai.route_invalid", "per la funzione "+key+" scegli fornitore e modello")
			}
			routes[key] = Route{ProviderID: r.ProviderID, Model: r.Model, Reasoning: r.Reasoning}
		case r.Tier == TierFast || r.Tier == TierDeep:
			if f, _ := featureByKey(key); f.Tier != r.Tier {
				routes[key] = Route{Tier: r.Tier, Reasoning: r.Reasoning}
			} else if r.Reasoning != "" {
				routes[key] = Route{Reasoning: r.Reasoning}
			}
		case r.Tier == "":
			if r.Reasoning != "" {
				routes[key] = Route{Reasoning: r.Reasoning}
			}
		default:
			return Settings{}, invalid("routes", "ai.route_invalid", "livello sconosciuto per la funzione "+key)
		}
	}
	rj, _ := json.Marshal(routes)
	if _, err := tx.Exec(ctx, `insert into ai_settings (tenant_id, enabled, mask_personal_data, monthly_budget_usd, monthly_token_budget,
			retention_days, fast_provider_id, fast_model, deep_provider_id, deep_model, routes, mcp_enabled, fast_reasoning, deep_reasoning,
			submit_analysis, updated_at)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, now())
		on conflict (tenant_id) do update set enabled = excluded.enabled, mask_personal_data = excluded.mask_personal_data,
			monthly_budget_usd = excluded.monthly_budget_usd, monthly_token_budget = excluded.monthly_token_budget,
			retention_days = excluded.retention_days, fast_provider_id = excluded.fast_provider_id, fast_model = excluded.fast_model,
			deep_provider_id = excluded.deep_provider_id, deep_model = excluded.deep_model, routes = excluded.routes,
			mcp_enabled = excluded.mcp_enabled, fast_reasoning = excluded.fast_reasoning, deep_reasoning = excluded.deep_reasoning,
			submit_analysis = excluded.submit_analysis, updated_at = now()`,
		in.Enabled, in.MaskPersonalData, in.MonthlyBudgetUSD, in.MonthlyTokenBudget, in.RetentionDays,
		sqlval.Nullable(in.Fast.ProviderID), sqlval.Nullable(in.Fast.Model), sqlval.Nullable(in.Deep.ProviderID), sqlval.Nullable(in.Deep.Model), rj, in.MCPEnabled,
		in.Fast.Reasoning, in.Deep.Reasoning, in.SubmitAnalysis); err != nil {
		return Settings{}, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "ai.settings.update", EntityType: "ai_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"enabled": in.Enabled, "mask_personal_data": in.MaskPersonalData, "retention_days": in.RetentionDays,
			"fast_model": in.Fast.Model, "deep_model": in.Deep.Model, "fast_reasoning": in.Fast.Reasoning, "deep_reasoning": in.Deep.Reasoning, "routes": len(routes), "mcp_enabled": in.MCPEnabled,
			"submit_analysis": in.SubmitAnalysis, "monthly_budget_usd": in.MonthlyBudgetUSD, "monthly_token_budget": in.MonthlyTokenBudget}}); err != nil {
		return Settings{}, err
	}
	return LoadSettings(ctx, tx)
}

// ---------------------------------------------------------------------
// Fornitori
// ---------------------------------------------------------------------

func secretContext(id string) string { return "ai-provider:" + id }

func (s *Service) listProviders(ctx context.Context, tx pgx.Tx) ([]ProviderRow, error) {
	rows, err := tx.Query(ctx, `select id::text, kind, name, coalesce(base_url, ''), secret_enc, no_tools_models,
		price_input_usd::float8, price_output_usd::float8, coalesce(region, ''), coalesce(project_id, ''),
   coalesce(billing_error_at > now() - interval '5 minutes',false),updated_at
  from ai_providers order by created_at, name`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ProviderRow, error) {
		var p ProviderRow
		err := r.Scan(&p.ID, &p.Kind, &p.Name, &p.BaseURL, &p.secret, &p.NoToolsModels, &p.PriceInput, &p.PriceOutput, &p.Region, &p.ProjectID, &p.BillingPaused, &p.configuredAt)
		p.HasKey = len(p.secret) > 0
		p.Local = s.isLocal(p)
		if p.NoToolsModels == nil {
			p.NoToolsModels = []string{}
		}
		return p, err
	})
	if list == nil {
		list = []ProviderRow{}
	}
	return list, err
}

// Providers elenca i fornitori del tenant (senza chiavi).
func (s *Service) Providers(ctx context.Context, tx pgx.Tx) ([]ProviderRow, error) {
	return s.listProviders(ctx, tx)
}

func (s *Service) provider(ctx context.Context, tx pgx.Tx, id string) (*ProviderRow, error) {
	list, err := s.listProviders(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, ErrNotFound
}

// isLocal: il fornitore è sulla rete interna o su questa macchina (i dati non escono).
func (s *Service) isLocal(p ProviderRow) bool {
	k, ok := s.kinds[p.Kind]
	if ok && !k.External {
		return true
	}
	if p.BaseURL == "" {
		return false
	}
	u, err := url.Parse(p.BaseURL)
	if err != nil {
		return false
	}
	return LocalHost(u.Hostname())
}

// LocalHost dice se un host è locale: localhost, nomi della rete di casa, indirizzi privati.
func LocalHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" {
		return true
	}
	for _, suf := range []string{".localhost", ".local", ".lan", ".internal", ".home.arpa"} {
		if strings.HasSuffix(h, suf) {
			return true
		}
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		ip = ip.Unmap()
		return ip.IsLoopback() || ip.IsPrivate()
	}
	return false
}

// ProviderInput crea o modifica un fornitore. APIKey vuota = invariata (RemoveKey la toglie);
// lo stesso per le credenziali dei cloud: vuote = invariate.
type ProviderInput struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	APIKey    string `json:"api_key"`
	RemoveKey bool   `json:"remove_key"`
	// Region e ProjectID: regione (Bedrock, Vertex) e progetto Google Cloud (Vertex).
	Region    string `json:"region"`
	ProjectID string `json:"project_id"`
	// Credenziali AWS per Bedrock in alternativa alla chiave API di Bedrock (APIKey).
	AWSAccessKeyID     string `json:"aws_access_key_id"`
	AWSSecretAccessKey string `json:"aws_secret_access_key"`
	AWSSessionToken    string `json:"aws_session_token"`
	// ServiceAccountJSON è la chiave JSON del service account Google Cloud (Vertex).
	ServiceAccountJSON string   `json:"service_account_json"`
	NoToolsModels      []string `json:"no_tools_models"`
	PriceInput         *float64 `json:"price_input_usd"`
	PriceOutput        *float64 `json:"price_output_usd"`
	// secret è il segreto nuovo da cifrare (chiave o credenziali del cloud in JSON); vuoto =
	// invariato. Lo prepara cleanProvider.
	secret string
}

func (s *Service) cleanProvider(in *ProviderInput, prev *ProviderRow) (Kind, error) {
	if prev != nil {
		in.Kind = prev.Kind
	}
	k, ok := s.kinds[in.Kind]
	if !ok {
		return Kind{}, invalid("kind", "ai.kind_unknown", "tipo di fornitore non disponibile")
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return k, invalid("name", "ai.name_required", "serve un nome (al massimo 80 caratteri)")
	}
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	switch {
	case k.NeedsURL || (k.OptionalURL && in.BaseURL != ""):
		base, err := s.normalizeURL(in.BaseURL, k.URLSuffix)
		if err != nil {
			return k, &Error{Status: 422, Code: "ai.base_url_invalid", Field: "base_url", Msg: err.Error()}
		}
		in.BaseURL = base
	default:
		in.BaseURL = ""
	}
	if err := cleanCloud(k, in, prev); err != nil {
		return k, err
	}
	if k.Cloud == "" {
		in.Region, in.ProjectID = "", ""
		in.APIKey = strings.TrimSpace(in.APIKey)
		if len(in.APIKey) > 4000 || strings.ContainsAny(in.APIKey, " \n\r\t") {
			return k, invalid("api_key", "ai.key_invalid", "chiave non valida")
		}
		if k.NeedsKey && in.APIKey == "" && (prev == nil || !prev.HasKey || in.RemoveKey) {
			return k, invalid("api_key", "ai.key_required", "serve la chiave del fornitore")
		}
		in.secret = in.APIKey
	}
	var models []string
	for _, m := range in.NoToolsModels {
		m = strings.TrimSpace(m)
		if m != "" && utf8.RuneCountInString(m) <= 200 && !slices.Contains(models, m) {
			models = append(models, m)
		}
	}
	if len(models) > 100 {
		return k, invalid("no_tools_models", "ai.too_many_models", "al massimo 100 modelli")
	}
	if models == nil {
		models = []string{}
	}
	in.NoToolsModels = models
	for _, p := range []*float64{in.PriceInput, in.PriceOutput} {
		if p != nil && (*p < 0 || *p > 10000) {
			return k, invalid("price_input_usd", "ai.price_range", "prezzo per milione di token tra 0 e 10000 dollari")
		}
	}
	return k, nil
}

// normalizeURL controlla l'indirizzo base con la politica di rete dei connettori; a un
// indirizzo senza percorso aggiunge suffix («/v1» per i compatibili OpenAI).
func (s *Service) normalizeURL(raw, suffix string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("serve l'indirizzo base del servizio (es. http://localhost:11434/v1)")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("indirizzo non valido: serve http:// o https:// con l'host")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("l'indirizzo non può contenere credenziali, parametri o frammenti")
	}
	local := LocalHost(u.Hostname())
	if local && !s.o.AllowPrivate && !s.o.Dev {
		return "", errors.New("l'operatore non ha consentito gli indirizzi interni (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	if !local && u.Scheme != "https" && !s.o.Dev {
		return "", errors.New("verso un servizio esterno serve https://")
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && (ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast()) {
		return "", errors.New("indirizzo non consentito")
	}
	if net.ParseIP(u.Hostname()) == nil && len(u.Hostname()) > 253 {
		return "", errors.New("nome dell'host troppo lungo")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path == "" {
		u.Path = suffix
	}
	return u.String(), nil
}

// CreateProvider aggiunge un fornitore; la chiave si cifra con la chiave applicativa legata all'id.
func (s *Service) CreateProvider(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ProviderInput) (*ProviderRow, error) {
	if _, err := s.cleanProvider(&in, nil); err != nil {
		return nil, err
	}
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from ai_providers`).Scan(&n); err != nil {
		return nil, err
	}
	if n >= 20 {
		return nil, invalid("name", "ai.too_many_providers", "al massimo 20 fornitori")
	}
	id := db.NewID()
	var sealed []byte
	if in.secret != "" {
		var err error
		if sealed, err = s.o.Box.Seal([]byte(in.secret), secretContext(id)); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `insert into ai_providers (tenant_id, id, kind, name, base_url, secret_enc, no_tools_models, price_input_usd, price_output_usd,
			region, project_id)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, id, in.Kind, in.Name, sqlval.Nullable(in.BaseURL), sealed, in.NoToolsModels,
		in.PriceInput, in.PriceOutput, sqlval.Nullable(in.Region), sqlval.Nullable(in.ProjectID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "ai.provider.create", EntityType: "ai_provider", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"kind": in.Kind, "base_url": in.BaseURL, "key": in.secret != "", "region": in.Region, "project_id": in.ProjectID}}); err != nil {
		return nil, err
	}
	return s.provider(ctx, tx, id)
}

// UpdateProvider modifica un fornitore (il tipo non cambia).
func (s *Service) UpdateProvider(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ProviderInput) (*ProviderRow, error) {
	prev, err := s.provider(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.cleanProvider(&in, prev); err != nil {
		return nil, err
	}
	sealed := prev.secret
	keyChanged := false
	switch {
	case in.secret != "":
		if sealed, err = s.o.Box.Seal([]byte(in.secret), secretContext(id)); err != nil {
			return nil, err
		}
		keyChanged = true
	case in.RemoveKey:
		sealed, keyChanged = nil, true
	}
	if _, err := tx.Exec(ctx, `update ai_providers set name = $2, base_url = $3, secret_enc = $4, no_tools_models = $5,
		price_input_usd = $6, price_output_usd = $7, region = $8, project_id = $9,billing_error_at = case when secret_enc is distinct from $4 or base_url is distinct from $3 or project_id is distinct from $9 then null else billing_error_at end, updated_at = now() where id = $1`,
		id, in.Name, sqlval.Nullable(in.BaseURL), sealed, in.NoToolsModels, in.PriceInput, in.PriceOutput, sqlval.Nullable(in.Region), sqlval.Nullable(in.ProjectID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "ai.provider.update", EntityType: "ai_provider", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"base_url": in.BaseURL, "key_changed": keyChanged, "region": in.Region, "project_id": in.ProjectID}}); err != nil {
		return nil, err
	}
	return s.provider(ctx, tx, id)
}

// DeleteProvider toglie un fornitore che nessun livello e nessuna funzione usa.
func (s *Service) DeleteProvider(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if _, err := s.provider(ctx, tx, id); err != nil {
		return err
	}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return err
	}
	used := st.Fast.ProviderID == id || st.Deep.ProviderID == id
	for _, r := range st.Routes {
		used = used || r.ProviderID == id
	}
	if used {
		return &Error{Status: 409, Code: "ai.provider_in_use", Msg: "il fornitore è usato da un livello o da una funzione: cambiali prima di toglierlo"}
	}
	if _, err := tx.Exec(ctx, `delete from ai_providers where id = $1`, id); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "ai.provider.delete", EntityType: "ai_provider", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// instance crea l'adattatore del fornitore con la chiave decifrata (solo in memoria).
func (s *Service) instance(p *ProviderRow) (Provider, Kind, error) {
	k, ok := s.kinds[p.Kind]
	if !ok {
		return nil, Kind{}, &Error{Status: 409, Code: "ai.kind_unavailable", Msg: "il tipo di fornitore non è disponibile in questa installazione"}
	}
	cfg := ProviderConfig{BaseURL: p.BaseURL, Local: p.Local, Region: p.Region, ProjectID: p.ProjectID}
	if len(p.secret) > 0 {
		key, err := s.o.Box.Open(p.secret, secretContext(p.ID))
		if err != nil {
			return nil, k, &Error{Status: 409, Code: "ai.key_unreadable", Msg: "la chiave del fornitore non si decifra: inseriscila di nuovo"}
		}
		cfg.APIKey = string(key)
	}
	hc, err := s.httpClient(p)
	if err != nil {
		return nil, k, err
	}
	cfg.HTTPClient = hc
	prov, err := k.New(cfg)
	return prov, k, err
}

// Anche la costruzione del client può consultare un gestore di credenziali.
// La lettura della configurazione termina prima di qualsiasi accesso alla rete.
func (s *Service) probeSettings(ctx context.Context, tenantID, id string, chooseModel bool) (*ProviderRow, string, error) {
	var p *ProviderRow
	var model string
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		p, err = s.provider(ctx, tx, id)
		if err == nil && chooseModel {
			model = s.testModel(ctx, tx, p, s.kinds[p.Kind])
		}
		return err
	})
	return p, model, err
}

func (s *Service) ProviderModels(ctx context.Context, tenantID, id string) ([]ModelInfo, error) {
	p, _, err := s.probeSettings(ctx, tenantID, id, false)
	if err != nil {
		return nil, err
	}
	prov, k, err := s.instance(p)
	if err != nil {
		return nil, err
	}
	return providerModels(ctx, prov, k)
}

// Unisce i modelli dichiarati dal servizio a quelli proposti da Regia.
func providerModels(ctx context.Context, prov Provider, k Kind) ([]ModelInfo, error) {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := prov.Models(cctx)
	if err != nil {
		return nil, err
	}
	for _, m := range k.Proposed {
		i := slices.IndexFunc(list, func(x ModelInfo) bool { return x.ID == m.ID })
		if i < 0 {
			list = append(list, m)
		} else if list[i].Tier == "" {
			list[i].Tier = m.Tier
		}
	}
	return list, nil
}

// TestResult è l'esito della prova di connessione di un fornitore.
type TestResult struct {
	OK bool `json:"ok"`
	// Models sono i modelli del fornitore (quelli dichiarati dal servizio uniti ai proposti).
	Models []ModelInfo `json:"models"`
	// Model è il modello provato (Bedrock, Vertex), se la prova ne usa uno.
	Model string `json:"model,omitempty"`
	// NoTools sono i modelli che il servizio dichiara senza strumenti, segnati adesso come tali.
	NoTools   []string `json:"no_tools"`
	LatencyMS int64    `json:"latency_ms"`
}

// TestProvider prova la connessione: elenca i modelli e, per i cloud senza elenco, verifica
// credenziali, regione e accesso a un modello con il conteggio dei token (gratuito, niente
// testo generato). I modelli che il servizio dichiara senza strumenti (Ollama) si aggiungono
// a quelli segnati: fanno solo riassunti e bozze, e l'interfaccia lo dice. Non consuma budget.
func (s *Service) TestProvider(ctx context.Context, tenantID string, actor engine.Actor, id, model string) (*TestResult, error) {
	model = strings.TrimSpace(model)
	if utf8.RuneCountInString(model) > 200 {
		return nil, invalid("model", "ai.model_required", "modello non valido")
	}
	p, fallback, err := s.probeSettings(ctx, tenantID, id, model == "")
	if err != nil {
		return nil, err
	}
	start := s.o.Now()
	prov, k, err := s.instance(p)
	if err != nil {
		return nil, err
	}
	list, err := providerModels(ctx, prov, k)
	if err != nil {
		return nil, err
	}
	out := &TestResult{OK: true, Models: list, NoTools: []string{}}
	if t, ok := prov.(Tester); ok {
		if model == "" {
			model = fallback
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if err := t.Test(cctx, model); err != nil {
			return nil, err
		}
		out.Model = model
	}
	out.LatencyMS = s.o.Now().Sub(start).Milliseconds()
	marked := p.NoToolsModels
	for _, m := range list {
		if m.Tools != nil && !*m.Tools && !slices.Contains(marked, m.ID) && len(marked) < 100 {
			marked = append(marked, m.ID)
			out.NoTools = append(out.NoTools, m.ID)
		}
	}
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		// Durante la chiamata un altro amministratore può aver cambiato il
		// fornitore. Il risultato appartiene solo alla configurazione letta.
		var updated time.Time
		err := tx.QueryRow(ctx, "select updated_at from ai_providers where id = $1 for update", id).Scan(&updated)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !p.configuredAt.Equal(updated) {
			return &Error{Status: 409, Code: "ai.provider_changed", Msg: i18n.Tc(ctx, "ai.provider_changed")}
		}
		if len(out.NoTools) > 0 {
			if _, err := tx.Exec(ctx, `update ai_providers set no_tools_models = $2, updated_at = now() where id = $1`, id, marked); err != nil {
				return err
			}
		}
		return audit.Append(ctx, tx, audit.Event{Action: "ai.provider.test", EntityType: "ai_provider", EntityID: id,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"models": len(list), "model": out.Model, "no_tools": out.NoTools}})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// testModel sceglie il modello da provare: quello di un livello che usa il fornitore,
// altrimenti il primo proposto da Regia.
func (s *Service) testModel(ctx context.Context, tx pgx.Tx, p *ProviderRow, k Kind) string {
	if st, err := LoadSettings(ctx, tx); err == nil {
		for _, c := range []TierChoice{st.Fast, st.Deep} {
			if c.ProviderID == p.ID && c.Model != "" {
				return c.Model
			}
		}
	}
	for _, m := range k.Proposed {
		if m.Tier == TierFast {
			return m.ID
		}
	}
	if len(k.Proposed) > 0 {
		return k.Proposed[0].ID
	}
	return ""
}

// Kinds sono i tipi di fornitore disponibili, nell'ordine di registrazione.
func (s *Service) Kinds() []Kind {
	out := make([]Kind, 0, len(s.order))
	for _, k := range s.order {
		out = append(out, s.kinds[k])
	}
	return out
}

// toolsFor: il modello del fornitore sa chiamare strumenti?
func toolsFor(p *ProviderRow, model string) bool {
	return !slices.Contains(p.NoToolsModels, model)
}
