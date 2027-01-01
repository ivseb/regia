package ai

// Dati tipizzati che le funzioni AI scrivono nel registro di audit e nelle notifiche. Le chiavi
// JSON sono quelle delle mappe che sostituiscono e i campi stanno in ordine alfabetico delle
// chiavi, come le serializzava una mappa.

// settingsAudit è il dato che il registro conserva a ogni salvataggio delle impostazioni.
type settingsAudit struct {
	DeepModel          string   `json:"deep_model"`
	DeepReasoning      string   `json:"deep_reasoning"`
	Enabled            bool     `json:"enabled"`
	FastModel          string   `json:"fast_model"`
	FastReasoning      string   `json:"fast_reasoning"`
	MaskPersonalData   bool     `json:"mask_personal_data"`
	MCPEnabled         bool     `json:"mcp_enabled"`
	MonthlyBudgetUSD   *float64 `json:"monthly_budget_usd"`
	MonthlyTokenBudget *int64   `json:"monthly_token_budget"`
	RetentionDays      int      `json:"retention_days"`
	Routes             int      `json:"routes"`
	SubmitAnalysis     bool     `json:"submit_analysis"`
}

// providerCreateAudit, providerUpdateAudit e providerTestAudit sono i dati del registro per i fornitori.
type providerCreateAudit struct {
	BaseURL   string `json:"base_url"`
	Key       bool   `json:"key"`
	Kind      string `json:"kind"`
	ProjectID string `json:"project_id"`
	Region    string `json:"region"`
}

type providerUpdateAudit struct {
	BaseURL    string `json:"base_url"`
	KeyChanged bool   `json:"key_changed"`
	ProjectID  string `json:"project_id"`
	Region     string `json:"region"`
}

// providerDeletedAudit è il nome del fornitore tolto: dopo, dall'identificativo non si risale più a quale fosse.
type providerDeletedAudit struct {
	Name string `json:"name"`
}

type providerTestAudit struct {
	Model   string   `json:"model"`
	Models  int      `json:"models"`
	NoTools []string `json:"no_tools"`
}

// grcDraftAudit è il dato del registro quando la bozza GRC diventa una pagina.
type grcDraftAudit struct {
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Space  string `json:"space"`
}

// triageLinkAudit è il dato del registro quando la persona accetta il collegamento a un asset.
type triageLinkAudit struct {
	AssetID string `json:"asset_id"`
}

// proposalApplied è il dato del registro quando una proposta viene applicata.
type proposalApplied struct {
	Tool string `json:"tool"`
}

// budgetWarning è il dato dell'avviso al superamento dell'80% del budget, per il registro.
type budgetWarning struct {
	Month   string `json:"month"`
	Percent int    `json:"percent"`
}

// budgetWarningNotice è la notifica agli amministratori: lo stesso avviso più l'evento.
type budgetWarningNotice struct {
	Event   string `json:"event"`
	Month   string `json:"month"`
	Percent int    `json:"percent"`
}

// wikiFailedNotice è la notifica alla persona quando l'aggiornamento della wiki non riesce.
type wikiFailedNotice struct {
	Code  string `json:"code"`
	Event string `json:"event"`
}
