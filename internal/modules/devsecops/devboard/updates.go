package devboard

import (
	"time"
)

// ---------------------------------------------------------------------------
// Blocco per Renovate e debito degli override

// FixLock è un pacchetto che Renovate non deve toccare: c'è una correzione in corso.
type FixLock struct {
	Package string  `json:"package"`
	Service string  `json:"service"`
	Fix     string  `json:"fix"`
	Status  string  `json:"status"`
	URL     *string `json:"url"`
}

// DepPackage è un pacchetto mosso da un aggiornamento.
type DepPackage struct {
	Name    string `json:"name"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	DepType string `json:"dep_type,omitempty"`
}

// DependencyUpdate è un aggiornamento proposto dal robot e ancora aperto.
type DependencyUpdate struct {
	ID         string  `json:"id"`
	ServiceID  string  `json:"service_id"`
	Service    string  `json:"service"`
	Ref        string  `json:"ref"`
	Engine     string  `json:"engine"`
	Title      string  `json:"title"`
	URL        *string `json:"url"`
	UpdateType string  `json:"update_type"`
	// State: open (c'è la pull request) o pending_approval (il robot l'ha trovato e la apre solo
	// quando qualcuno la chiede dal suo cruscotto nel repository).
	State    string       `json:"state"`
	Packages []DepPackage `json:"packages"`
	// Impact: il confronto con l'immagine proposta, se la pipeline l'ha mandato.
	Impact    *UpdateImpact `json:"impact"`
	Override  bool          `json:"override"`
	Automerge bool          `json:"automerge"`
	OpenedAt  time.Time     `json:"opened_at"`
	SeenAt    time.Time     `json:"seen_at"`
	Days      int           `json:"days"`
	// Locked: i pacchetti bloccati da una correzione in corso che l'aggiornamento tocca, con la correzione.
	Locked []FixLock `json:"locked"`
	// Risk: ok, locked (litiga con una correzione in corso), override (introduce un override).
	Risk string `json:"risk"`
	// L'applicazione del servizio (nil se il servizio non ne ha una).
	ApplicationKey *string `json:"application_key"`
	Application    *string `json:"application"`
}

// UpdateImpact è l'effetto di un aggiornamento sulle vulnerabilità, calcolato dalla pipeline.
type UpdateImpact struct {
	Closes     SevSplit  `json:"closes"`
	Adds       SevSplit  `json:"adds"`
	Remains    SevSplit  `json:"remains"`
	Target     string    `json:"target,omitempty"`
	AnalyzedAt time.Time `json:"analyzed_at,omitzero"`
}

// MaxImpactCount è il massimo accettato per ciascun conteggio d'impatto di un aggiornamento di
// dipendenza; oltre il valore, i numeri sono considerati errati.
const MaxImpactCount = 1000000

// Valid dice se i conteggi sono sensati (non negativi, non assurdi).
func (s SevSplit) Valid() bool {
	for _, n := range []int{s.Critical, s.High, s.Other} {
		if n < 0 || n > MaxImpactCount {
			return false
		}
	}
	return true
}

// SevSplit divide un numero di vulnerabilità per gravità.
type SevSplit struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Other    int `json:"other"`
}
