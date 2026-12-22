package core

import (
	"time"
)

// Element è la vista di un elemento restituita dal motore.
type Element struct {
	ID            string         `json:"id"`
	Key           string         `json:"key"` // es. DEM-12; vuota per le bozze
	SpaceID       string         `json:"space_id"`
	SpaceKey      string         `json:"space_key"`
	TypeID        string         `json:"type_id"`
	TypeKey       string         `json:"type"`
	TypeName      string         `json:"type_name"`
	Number        *int64         `json:"number"`
	Title         string         `json:"title"`
	BodyText      string         `json:"body_text"`
	StateID       *string        `json:"state_id"`
	State         string         `json:"state"`
	StateCategory string         `json:"state_category"`
	AssigneeID    *string        `json:"assignee_id"`
	ReporterID    *string        `json:"reporter_id"`
	ParentID      *string        `json:"parent_id"`
	Fields        map[string]any `json:"fields"`
	Version       int            `json:"version"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	ResolvedAt    *time.Time     `json:"resolved_at"`
	// ProcessVersionID: versione del processo su cui si trova l'elemento (nil = tipo senza processo).
	ProcessVersionID *string `json:"process_version_id"`
	// StartAt e DueAt: finestra pianificata (giorni interi), usata dal Gantt e dalla roadmap.
	StartAt *time.Time `json:"start_at"`
	DueAt   *time.Time `json:"due_at"`
	// Tags: etichette dell'elemento, solo nelle liste (la ricerca le aggiunge con AttachTags).
	Tags []Tag `json:"tags,omitempty"`
	// Confidential: l'elemento è una richiesta riservata o dipende da una (confidentiality.go).
	Confidential bool `json:"confidential,omitempty"`
	// UnitID: unità responsabile; gli incarichi su quell'unità (o su un'antenata) valgono qui.
	UnitID *string `json:"unit_id,omitempty"`
	// SharedWrite: le unità con cui l'elemento (o un suo contenitore) è condiviso a livello «collabora».
	SharedWrite []string `json:"-"`
}
