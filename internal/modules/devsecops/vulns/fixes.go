package vulns

import (
	"time"
)

// Correzioni: elenco, dettaglio come linea del tempo, firme sul giallo e sul rosso, ritiro,
// blocco per Renovate e debito degli override.

// FixItem è una correzione nell'elenco.
type FixItem struct {
	ID          string     `json:"id"`
	Number      int        `json:"number"`
	Code        string     `json:"code"` // FX-n
	ServiceID   string     `json:"service_id"`
	Service     string     `json:"service"`
	AppID       *string    `json:"application_id"`
	AppKey      *string    `json:"application_key"`
	App         *string    `json:"application"`
	Criticality *string    `json:"criticality"`
	Ref         string     `json:"ref"`
	BaseVersion string     `json:"base_version"`
	Version     string     `json:"version"`
	Status      string     `json:"status"`
	Engine      string     `json:"engine"`
	URL         *string    `json:"url"`
	Strategy    string     `json:"strategy"`
	Verdict     string     `json:"verdict"`
	Recheck     string     `json:"recheck"`
	Fixed       []string   `json:"fixed"`
	FirstAt     time.Time  `json:"first_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ReleasedAt  *time.Time `json:"released_at"`
	WithdrawnAt *time.Time `json:"withdrawn_at"`
	// Firma: Approval è none (verde o già firmata), pending, rejected. Approvals/Needed contano
	// le firme raccolte e quelle che servono al livello del verdetto.
	Approval      string     `json:"approval"`
	ApprovedLevel string     `json:"approved_level"`
	AskedAt       *time.Time `json:"approval_asked_at"`
	Approvals     int        `json:"approvals"`
	Needed        int        `json:"approvals_needed"`
	// SignBy dice chi firma: security, oppure security_or_lead (anche il responsabile dell'applicazione).
	SignBy string `json:"sign_by"`
}

// FixStats sono i numeri delle correzioni per il cruscotto (ultimi PhaseDays giorni).
type FixStats struct {
	Total         int `json:"total"`
	Green         int `json:"green"`
	Yellow        int `json:"yellow"`
	Red           int `json:"red"`
	Withdrawn     int `json:"withdrawn"`
	Pending       int `json:"pending"`
	OverrideDebts int `json:"override_debts"`
}
