package processes

import (
	"encoding/json"

	"regia/internal/engine"
)

// Corpi di richiesta e risposte dei gestori dei processi. I campi seguono le chiavi JSON
// della risposta originale; le liste nulle restano nulle perché il client distingue
// «nessun dato» da «lista vuota».

type processListResponse struct {
	Items   []engine.ProcessInfo `json:"items"`
	Checks  []string             `json:"checks"`
	Actions []string             `json:"actions"`
}

type saveDraftInput struct {
	Definition json.RawMessage `json:"definition"`
	Notes      string          `json:"notes"`
	// Changes: dati, blocchi e legami che entrano in vigore con la bozza; assente = restano quelli già salvati.
	Changes *engine.VersionChanges `json:"changes"`
}

type elementLinksResponse struct {
	Items []engine.LinkState `json:"items"`
}

type importProcessResponse struct {
	Process  *engine.ProcessInfo `json:"process"`
	Problems []engine.Problem    `json:"problems"`
}

type checkConditionInput struct {
	Condition string `json:"condition"`
	Element   string `json:"element"`
}

type checkDefinitionInput struct {
	Definition json.RawMessage       `json:"definition"`
	Changes    engine.VersionChanges `json:"changes"`
}

type checkDefinitionResponse struct {
	Problems []engine.Problem   `json:"problems"`
	Moving   []engine.PhaseMove `json:"moving"`
}

type restoreVersionInput struct {
	Replace bool `json:"replace"`
}

type inForceInput struct {
	EffectiveFrom *string `json:"effective_from"`
	EffectiveTo   *string `json:"effective_to"` // "" = toglie la data di fine
}

type guideListResponse struct {
	Items []engine.Guide `json:"items"`
}
