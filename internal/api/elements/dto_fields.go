package elements

import (
	"regia/internal/engine"
	"regia/internal/platform/admin"
)

// Richieste e risposte dei campi, dei blocchi per fase e dei tipi di elemento.

type fieldListResponse struct {
	Items []engine.FieldConfig `json:"items"`
}

type queryFieldsResponse struct {
	Items []engine.FieldInfo `json:"items"`
}

type typeFieldsResponse struct {
	Items []engine.FieldView `json:"items"`
}

type groupListResponse struct {
	Items []admin.GroupRef `json:"items"`
}

type saveOptionsRequest struct {
	Options []engine.OptionInput `json:"options"`
}

type reorderFieldsRequest struct {
	Fields []string `json:"fields"`
}

type importFieldsResponse struct {
	Report *engine.ImportReport `json:"report"`
	DryRun bool                 `json:"dry_run"`
}

type setLockRequest struct {
	Until string `json:"until"`
}

// lockCorrectionRequest sceglie chi corregge sul posto un dato bloccato.
type lockCorrectionRequest struct {
	Roles []string `json:"roles"`
}

type lockProposalRequest struct {
	Accept bool `json:"accept"`
}

type elementLocksResponse struct {
	Locks    map[string]engine.FieldLock `json:"locks"`
	Proposal []engine.TypeLockItem       `json:"proposal"`
}

type typeListResponse struct {
	Items            []engine.TypeConfig `json:"items"`
	CreatableModules []string            `json:"creatable_modules"`
}

type typeNamesResponse struct {
	Items []engine.TypeName `json:"items"`
}

// stateLabelsResponse: nome della fase → lingua → etichetta; le chiavi sono dati dell'organizzazione.
type stateLabelsResponse struct {
	Items map[string]map[string]string `json:"items"`
}
