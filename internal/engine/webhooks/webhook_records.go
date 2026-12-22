package webhooks

import (
	"regia/internal/engine/webhooks/internal/webhooksql"
)

// Le strutture che finiscono nel corpo firmato e inviato all'esterno dichiarano i campi in
// ordine alfabetico di chiave JSON: è l'ordine con cui una mappa verrebbe scritta, e il
// corpo dei webhook già consegnati non deve cambiare.

type createAudit struct {
	Active bool     `json:"active"`
	Events []string `json:"events"`
	Filter bool     `json:"filter"`
}

// updateAudit: Active è nullo quando la modifica non tocca l'attivazione.
type updateAudit struct {
	Active *bool    `json:"active"`
	Events []string `json:"events"`
	Filter bool     `json:"filter"`
}

type redeliverAudit struct {
	Delivery    string `json:"delivery"`
	NewDelivery string `json:"new_delivery"`
}

type pingData struct {
	Message   string `json:"message"`
	WebhookID string `json:"webhook_id"`
}

// I valori della storia hanno tipo libero (sono JSON salvato dalle regole): restano `any`
// per riscriverli così come sono.
type createdData struct {
	Phase any `json:"phase"`
}

type phaseChangedData struct {
	Comment any `json:"comment"`
	From    any `json:"from"`
	To      any `json:"to"`
}

type commentData struct {
	CommentID  any     `json:"comment_id"`
	Restricted bool    `json:"restricted,omitempty"`
	Text       *string `json:"text,omitempty"`
}

type approvalDecidedData struct {
	Comment    any `json:"comment"`
	Conditions any `json:"conditions"`
	Decision   any `json:"decision"`
}

type reviewCompletedData struct {
	Outcome    any `json:"outcome"`
	Review     any `json:"review"`
	ReviewType any `json:"review_type"`
	Team       any `json:"team"`
}

func webhookOf(r webhooksql.ListWebhooksRow) Webhook {
	return Webhook{ID: r.ID, Name: r.Name, URL: r.Url, Events: r.Events, Filter: r.Filter, Active: r.Active,
		SecretHint: r.SecretHint, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, LastStatus: r.LastStatus, LastAt: r.LastAt,
		Failing: int(r.Failing), Pending: int(r.Pending)}
}

func deliveryOf(r webhooksql.ListDeliveriesRow) Delivery {
	return Delivery{ID: r.ID, EventID: r.EventID, Event: r.Event, Status: r.Status, Attempts: int(r.Attempts),
		ResponseStatus: intPtr(r.ResponseStatus), LastError: r.LastError, DurationMS: intPtr(r.DurationMs),
		NextAttemptAt: r.NextAttemptAt, LastAttemptAt: r.LastAttemptAt, CreatedAt: r.CreatedAt,
		RedeliveryOf: r.RedeliveryOf, Body: r.Body}
}

func intPtr(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}
