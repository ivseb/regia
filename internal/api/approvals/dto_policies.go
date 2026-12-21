package approvals

import (
	"regia/internal/engine"
	"regia/internal/engine/approval"
)

// Risposte dei gestori di «Chi approva», delle riassegnazioni, delle condizioni e dei sostituti.

type policyListResponse struct {
	Items []approval.PolicySummary `json:"items"`
}

type policyApproversResponse struct {
	Roles  []approval.Choice `json:"roles"`
	Bodies []approval.Choice `json:"bodies"`
	Groups []approval.Choice `json:"groups"`
}

type policyHistoryResponse struct {
	Items []approval.PolicyVersion `json:"items"`
}

type openApprovalsResponse struct {
	Items []approval.OpenItem `json:"items"`
}

type remindResponse struct {
	To []string `json:"to"`
}

type delegationCheckResponse struct {
	Warnings []approval.DelegationWarning `json:"warnings"`
}

type conditionFactsResponse struct {
	Facts  []engine.FactInfo `json:"facts"`
	Sample string            `json:"sample"`
}
