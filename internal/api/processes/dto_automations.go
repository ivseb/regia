package processes

import "regia/internal/engine"

// previewRuleRequest è il corpo dell'anteprima di una regola: tipo, evento, condizione e giorni.
type previewRuleRequest struct {
	Type      string `json:"type"`
	On        string `json:"on"`
	Condition string `json:"condition"`
	Days      int    `json:"days"`
}

// ruleRunsResponse è l'elenco delle ultime esecuzioni di una regola.
type ruleRunsResponse struct {
	Items []engine.RuleRunItem `json:"items"`
}

// automationRunsResponse è una pagina del registro delle automazioni; More dice se ce ne sono altre.
type automationRunsResponse struct {
	Items []engine.AutomationRun `json:"items"`
	More  bool                   `json:"more"`
}
