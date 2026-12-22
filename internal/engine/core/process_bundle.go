package core

// Bundle è il formato di export e import (anche dei pacchetti di partenza).
type Bundle struct {
	Format      string    `json:"format"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Type        string    `json:"type"`
	Priority    int       `json:"priority"`
	AppliesWhen string    `json:"applies_when,omitempty"`
	Version     int       `json:"version,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	ExportedAt  string    `json:"exported_at,omitempty"`
	Definition  *Workflow `json:"definition"`
}
