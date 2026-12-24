package shared

import (
	"strings"
	"time"

	"regia/internal/modules/access"
)

// Access è il servizio della revisione degli accessi (per il giro periodico in serve.go).
func (s *State) Access() *access.Service { return s.AccessService }

var romeTZ = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Rome"); err == nil {
		return l
	}
	return time.UTC
}()

// RomeTZ è il fuso con cui si leggono le date che non dicono il loro.
func RomeTZ() *time.Location { return romeTZ }

// ParseExpiry accetta un istante RFC 3339 o una data riferita al fuso di Roma e interpreta il campo vuoto come assenza di scadenza.
func ParseExpiry(v *string) (*time.Time, bool) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil, true
	}
	s := strings.TrimSpace(*v)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return &t, true
	}
	if d, err := time.ParseInLocation(time.DateOnly, s, romeTZ); err == nil {
		t := d.Add(24*time.Hour - time.Second)
		return &t, true
	}
	return nil, false
}
