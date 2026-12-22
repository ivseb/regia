package governance

import "time"

// Contenuto dei fatti che le scritture sulle sedute lasciano nella storia degli elementi e nel registro.

// statusAudit è ciò che il registro conserva del cambio di stato; il motivo c'è solo per l'annullamento.
type statusAudit struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason,omitempty"`
}

// decisionFact è il fatto che compare nella storia dell'elemento deciso.
type decisionFact struct {
	MeetingID   string    `json:"meeting_id"`
	Body        string    `json:"body"`
	ScheduledAt time.Time `json:"scheduled_at"`
	Decision    string    `json:"decision"`
	Note        string    `json:"note"`
	Conditions  string    `json:"conditions"`
	Purpose     string    `json:"purpose"`
}

// decisionAudit è ciò che il registro conserva della decisione, con quorum e avvisi di conflitto.
type decisionAudit struct {
	ElementID         string   `json:"element_id"`
	Decision          string   `json:"decision"`
	StepID            *string  `json:"step_id"`
	Present           int      `json:"present"`
	Required          int      `json:"required"`
	Conflicts         []string `json:"conflicts"`
	ConflictConfirmed bool     `json:"conflict_confirmed"`
}
