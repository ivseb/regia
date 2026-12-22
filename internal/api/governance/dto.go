package governance

import (
	"regia/internal/modules/governance"
	"regia/internal/platform/admin"
)

// itemsOut è la risposta di un elenco: la chiave `items` c'è sempre, anche se la lista è vuota.
type itemsOut[T any] struct {
	Items []T `json:"items"`
}

// bodiesOut è l'elenco degli organi con i tipi ammessi e i gruppi tra cui scegliere i membri.
type bodiesOut struct {
	Items  []governance.Body   `json:"items"`
	Kinds  map[string]string   `json:"kinds"`
	Groups []admin.GroupChoice `json:"groups"`
}

// minutesAudit è ciò che il registro conserva della pagina di verbale generata dal portafoglio.
type minutesAudit struct {
	Page      string `json:"page"`
	Decisions int    `json:"decisions"`
}
