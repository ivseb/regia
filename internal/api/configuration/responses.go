package configuration

import (
	"time"

	audithttp "regia/internal/api/audit"
	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// Le risposte di forma fissa dei gestori. I campi sono in ordine alfabetico di chiave JSON: le
// vecchie mappe venivano serializzate così, e le fotografie delle voci sensibili (Current) ne
// ricavano un'impronta che deve restare quella delle proposte già aperte.

// itemsOut è la risposta `{"items": [...]}`; una lista nulla resta `null`.
type itemsOut[T any] struct {
	Items []T `json:"items"`
}

// auditItemsOut è l'elenco dell'indice delle modifiche con il permesso di aprire il registro.
type auditItemsOut struct {
	CanAudit bool              `json:"can_audit"`
	Items    []configAuditItem `json:"items"`
}

// proposedOut risponde a una modifica diventata proposta a quattro occhi.
type proposedOut struct {
	ProposalID string `json:"proposal_id"`
	Proposed   bool   `json:"proposed"`
}

// restoreResult è l'esito (o l'anteprima) di un ripristino; le chiavi della proposta compaiono
// solo quando il ripristino è diventato una proposta.
type restoreResult struct {
	Action     string          `json:"action"`
	Area       string          `json:"area"`
	At         time.Time       `json:"at"`
	Changes    []RestoreChange `json:"changes"`
	Newer      int             `json:"newer"`
	ProposalID string          `json:"proposal_id,omitempty"`
	Proposed   bool            `json:"proposed,omitempty"`
	Restored   bool            `json:"restored"`
	Seq        int64           `json:"seq"`
}

// auditPageOut è una pagina della cronologia delle modifiche.
type auditPageOut struct {
	Actors     map[string]string                `json:"actors"`
	Entities   map[string]audithttp.AuditEntity `json:"entities"`
	Items      []audit.Entry                    `json:"items"`
	NextBefore *int64                           `json:"next_before,omitempty"`
	Restorable []int64                          `json:"restorable"`
}

// versionOut è la fotografia della versione di una politica.
type versionOut struct {
	Version int `json:"version"`
}

// approversOut: chi approva; T è la lista dei nomi (anteprima) o delle persone salvate.
type approversOut[T any] struct {
	Approvers []T `json:"approvers"`
}

// evidenceRowOut è una riga della mappatura delle evidenze di gate.
type evidenceRowOut struct {
	Key            string `json:"key"`
	ProductionOnly bool   `json:"production_only"`
	ValidDays      *int   `json:"valid_days"`
}

// processDraftOut è l'impronta della bozza di un processo; senza bozza resta `{"draft": null}`.
type processDraftOut struct {
	Draft  *string `json:"draft"`
	Hash   *string `json:"hash,omitempty"`
	Number *int    `json:"number,omitempty"`
}

// processPublishOut è l'esito della pubblicazione di un processo.
type processPublishOut struct {
	Problems []engine.Problem    `json:"problems"`
	Process  *engine.ProcessInfo `json:"process"`
}
