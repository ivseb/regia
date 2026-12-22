package webhooks

import "regia/internal/engine/webhooks"

// Le risposte dichiarano i campi in ordine alfabetico di chiave JSON, come li scriveva la mappa
// che sostituiscono: il corpo delle risposte resta identico byte per byte.

type listResponse struct {
	AllowPrivate bool                 `json:"allow_private"`
	Events       []webhooks.EventInfo `json:"events"`
	Items        []webhooks.Webhook   `json:"items"`
	Version      int                  `json:"version"`
}

type createdResponse struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

type secretResponse struct {
	Secret string `json:"secret"`
}

type deliveryIDResponse struct {
	DeliveryID string `json:"delivery_id"`
}

type deliveriesResponse struct {
	Items []webhooks.Delivery `json:"items"`
}
