package demand

import (
	"regia/internal/ai"
	"regia/internal/modules/demand"
)

type itemsOut[T any] struct {
	Items []T `json:"items"`
}

type currentCampaignOut struct {
	Campaign *demand.Strip `json:"campaign"`
}

type campaignGroupsOut struct {
	Groups    []demand.GroupChoice `json:"groups"`
	Subgroups []demand.GroupChoice `json:"subgroups"`
}

type campaignAddRequestsOut struct {
	Added int `json:"added"`
}

type intakeOut struct {
	Analysis *ai.Intake `json:"analysis"`
}

type impactDecisionOut struct {
	Created   []impAICreated      `json:"created"`
	Failed    []impAIFailed       `json:"failed"`
	Discarded int                 `json:"discarded"`
	Proposals []ai.ImpactProposal `json:"proposals"`
}

// Un tipo definito aggiungerebbe il suo nome agli errori di encoding/json
// restituiti al client. Gli alias conservano il dettaglio delle richieste non valide.
type campaignAddRequestsInput = struct {
	Refs []string `json:"refs"`
	All  bool     `json:"all"`
}

type campaignBaselineInput = struct {
	Note string `json:"note"`
}

type intakeRiskInput = struct {
	Accept bool `json:"accept"`
}

type impactDecisionInput = struct {
	Accept  []impAIAccept `json:"accept"`
	Discard []string      `json:"discard"`
}

type impactBacktestInput = struct {
	Limit int `json:"limit"`
}

type budgetCheckInput = struct {
	Mode string `json:"mode"`
}

type estimateReminder struct {
	Event        string `json:"event"`
	Request      string `json:"request"`
	RequestTitle string `json:"request_title"`
	Application  string `json:"application"`
}

type involvementEvent struct {
	Team       string  `json:"team"`
	TeamID     string  `json:"team_id"`
	Process    string  `json:"process"`
	Rule       string  `json:"rule"`
	Version    int     `json:"version"`
	Review     bool    `json:"review"`
	Work       bool    `json:"work"`
	ReviewType *string `json:"review_type,omitempty"`
}
