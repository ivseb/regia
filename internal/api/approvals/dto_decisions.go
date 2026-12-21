package approvals

import (
	"regia/internal/engine"
	"regia/internal/engine/approval"
)

// inboxResponse è la risposta di GET /approvals/inbox.
type inboxResponse struct {
	Items []approval.InboxItem `json:"items"`
}

// decideRequest è il corpo di POST /approvals/steps/{id}/decision.
type decideRequest struct {
	Decision   string `json:"decision"`
	Comment    string `json:"comment"`
	Conditions string `json:"conditions"`
	// Le condizioni una per una, con responsabile e scadenza.
	ConditionItems []approval.ConditionInput `json:"condition_items"`
}

// commonFactsResponse è la risposta di GET /conditions/common-facts.
type commonFactsResponse struct {
	Facts []engine.FactInfo `json:"facts"`
}
