package core

import (
	"time"
)

// Sections sono i testi del report (markdown).
type Sections struct {
	Summary   string            `json:"summary"`   // sintesi
	Done      string            `json:"done"`      // attività fatte nel periodo
	Next      string            `json:"next"`      // prossime attività
	Risks     string            `json:"risks"`     // rischi e problemi
	Decisions string            `json:"decisions"` // richieste di decisione
	Notes     map[string]string `json:"notes"`     // nota per semaforo: schedule, cost, scope, risk
}

// Report è uno status report.
type Report struct {
	ID             string     `json:"id"`
	ElementID      string     `json:"element_id"`
	ElementKey     string     `json:"element_key"`
	ElementTitle   string     `json:"element_title"`
	PeriodStart    *string    `json:"period_start"`
	PeriodEnd      string     `json:"period_end"`
	Status         string     `json:"status"` // draft | submitted
	Overall        string     `json:"overall"`
	Schedule       string     `json:"schedule"`
	Cost           string     `json:"cost"`
	Scope          string     `json:"scope"`
	Risk           string     `json:"risk"`
	Sections       Sections   `json:"sections"`
	Data           Snapshot   `json:"data"`
	AuthorID       *string    `json:"author_id"`
	Author         *string    `json:"author"`
	SubmittedAt    *time.Time `json:"submitted_at"`
	AcknowledgedBy *string    `json:"acknowledged_by"`
	Acknowledger   *string    `json:"acknowledged_by_name"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	Version        int        `json:"version"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	// PrevID è il report inviato precedente (per il confronto).
	PrevID         *string `json:"prev_id"`
	CanEdit        bool    `json:"can_edit"`
	CanAcknowledge bool    `json:"can_acknowledge"`
}
