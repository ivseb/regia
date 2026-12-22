package requirements

import (
	"encoding/json"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
)

// Corpi delle richieste.

type applyBaselineRequest struct {
	Catalog string `json:"catalog"`
}

type updateExceptionPolicyRequest struct {
	Rules []approval.Rule `json:"rules"`
}

type previewBaselineRequest struct {
	Condition string `json:"condition"`
	Scope     string `json:"scope"`
}

type validateCatalogRequest struct {
	Definition json.RawMessage `json:"definition"`
}

type saveCatalogDraftRequest struct {
	Definition json.RawMessage `json:"definition"`
	Notes      string          `json:"notes"`
}

type publishCatalogRequest struct {
	Notes string `json:"notes"`
}

// Risposte.

type inboxResponse struct {
	Items []requirements.InboxItem `json:"items"`
	More  bool                     `json:"more"`
}

type applyBaselineResponse struct {
	Created []string `json:"created"`
}

type configResponse struct {
	Catalogs []requirements.CatalogSummary  `json:"catalogs"`
	Settings *requirements.Settings         `json:"settings"`
	Policy   *requirements.Policy           `json:"policy"`
	Teams    []reviews.Team                 `json:"teams"`
	Roles    []engine.StakeholderRoleChoice `json:"roles"`
	Statuses map[string]string              `json:"statuses"`
	CanEdit  bool                           `json:"can_edit"`
	Checks   []string                       `json:"checks"`
}

type previewBaselineResponse struct {
	Items []requirements.PreviewItem `json:"items"`
}

type validateCatalogResponse struct {
	Problems []engine.Problem `json:"problems"`
}
