package core

import (
	"time"
)

// Period è un periodo di calcolo.
type Period struct {
	Kind  string
	Start time.Time
	End   time.Time // escluso
}

// Bounded dice se la misura va limitata al periodo; con «now» si conta tutto lo stato di oggi.
func (p Period) Bounded() bool { return p.Kind != "now" }

// Last è l'ultimo giorno del periodo (incluso).
func (p Period) Last() time.Time { return p.End.AddDate(0, 0, -1) }

// StoredEnd è l'ultimo giorno del periodo come lo si registra (period_end è incluso).
func (p Period) StoredEnd() time.Time {
	if p.Kind == "now" {
		return p.Start
	}
	return p.Last()
}

// bounds sono gli estremi del periodo come istanti nel fuso del tenant.
func (p Period) bounds(loc *time.Location) (time.Time, time.Time) {
	at := func(d time.Time) time.Time { return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc) }
	return at(p.Start), at(p.End)
}
